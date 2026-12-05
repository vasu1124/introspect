// Package dynconfig demonstrates reloading configuration without a restart.
//
// The ConfigMap "introspect-dynconfig" is mounted at /etc/config/dynconfig/.
// When it changes, Kubernetes swaps the files in that directory, fsnotify
// tells us, we re-read the file and push the new state to the browser over a
// WebSocket. Outside a cluster the same works with a local file.
package dynconfig

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/olahol/melody"
	"github.com/spf13/viper"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/kube"
	"github.com/vasu1124/introspect/pkg/logger"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/yaml"
)

const (
	configFileName = "example.yaml"
	maxEvents      = 50
)

// FsEvent represents a logged filesystem notification event.
type FsEvent struct {
	ID        int64  `json:"id"`
	Timestamp string `json:"timestamp"`
	Op        string `json:"op"`
	File      string `json:"file"`
	Message   string `json:"message"`
}

// StateMessage represents a WebSocket message sent to connected clients.
type StateMessage struct {
	Type          string    `json:"type"` // "init" or "fsnotify"
	RawContent    string    `json:"rawContent"`
	ConfigJSON    string    `json:"configJson"`
	ConfigMapName string    `json:"configMapName,omitempty"`
	Namespace     string    `json:"namespace,omitempty"`
	InCluster     bool      `json:"inCluster"`
	Event         *FsEvent  `json:"event,omitempty"`
	Events        []FsEvent `json:"events,omitempty"`
}

// Handler implements handler.Handler for the dynamic config endpoint.
type Handler struct {
	config        *viper.Viper
	kubeClient    kubernetes.Interface // nil outside a cluster
	configMapName string
	namespace     string
	localFilePath string // written by "apply" when not in a cluster
	melody        *melody.Melody

	mu         sync.RWMutex // protects the fields below
	example    map[string]any
	rawContent string
	eventLog   []FsEvent
}

// New creates a new dynconfig handler.
func New() *Handler {
	client, err := kube.Clientset()
	if err != nil {
		logger.Log.Info("[dynconfig] running without cluster connection", "reason", err.Error())
		client = nil
	}
	return NewWithClient(client)
}

// NewWithClient creates a new dynconfig handler with an optional kubernetes
// client (tests pass a fake one).
func NewWithClient(client kubernetes.Interface) *Handler {
	h := &Handler{
		example:       make(map[string]any),
		configMapName: "introspect-dynconfig",
		namespace:     kube.Namespace(),
		kubeClient:    client,
		melody:        melody.New(),
	}
	if customCM := os.Getenv("DYNCONFIG_CONFIGMAP_NAME"); customCM != "" {
		h.configMapName = customCM
	}

	v := viper.New()
	v.SetConfigName("example")
	v.AddConfigPath("/etc/config/dynconfig")
	v.AddConfigPath("./config/dynconfig")
	v.AddConfigPath("./etc/config/dynconfig")
	v.AddConfigPath("./etc/config")
	v.AddConfigPath("/etc/config")
	h.config = v

	h.readCurrentState()

	h.localFilePath = v.ConfigFileUsed()
	if h.localFilePath == "" {
		h.localFilePath = "./config/dynconfig/" + configFileName
	}

	// Send the full current state to every newly connected browser.
	h.melody.HandleConnect(func(s *melody.Session) {
		if b, err := json.Marshal(h.stateMessage("init", nil)); err == nil {
			_ = s.Write(b)
		}
	})

	return h
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "dynconfig"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("GET /dynconfig", h.ServeHTTP)
	mux.HandleFunc("POST /dynconfig/apply", h.handleApply)
	mux.HandleFunc("GET /dynconfigws", func(w http.ResponseWriter, r *http.Request) {
		_ = h.melody.HandleRequest(w, r)
	})
	logger.Log.Info("[dynconfig] registered /dynconfig, /dynconfig/apply, /dynconfigws")

	go h.watchConfig(ctx)
}

// ServeHTTP handles the dynconfig UI request.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	state := h.stateMessage("init", nil)
	data := struct {
		assets.CommonData
		ConfigJSON    string
		RawContent    string
		ConfigMapName string
		Namespace     string
		InCluster     bool
		Events        []FsEvent
	}{
		CommonData:    assets.Common(),
		ConfigJSON:    state.ConfigJSON,
		RawContent:    state.RawContent,
		ConfigMapName: state.ConfigMapName,
		Namespace:     state.Namespace,
		InCluster:     state.InCluster,
		Events:        state.Events,
	}

	if err := assets.ExecuteTemplate(w, "dynamicconfig.html", data); err != nil {
		logger.Log.Error(err, "[dynconfig] executing template")
	}
}

// writeJSON sends v as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"success": false, "error": msg})
}

// handleApply saves the YAML from the UI editor: into the ConfigMap when in
// a cluster, or into the local file otherwise. Either way, the file watcher
// then picks up the change, exactly as if you had used kubectl or an editor.
func (h *Handler) handleApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	var parsed any
	if err := yaml.Unmarshal([]byte(req.Content), &parsed); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Invalid YAML: %v", err))
		return
	}

	if h.kubeClient != nil {
		if err := h.applyConfigMap(r.Context(), req.Content); err != nil {
			logger.Log.Error(err, "[dynconfig] failed to apply ConfigMap", "configMap", h.configMapName)
			writeError(w, http.StatusInternalServerError, fmt.Sprintf("Kubernetes error: %v", err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"message": fmt.Sprintf("ConfigMap '%s' updated in cluster (namespace: %s). Waiting for volume synchronization...", h.configMapName, h.namespace),
		})
		return
	}

	if err := os.MkdirAll(filepath.Dir(h.localFilePath), 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to create directory: %v", err))
		return
	}
	if err := os.WriteFile(h.localFilePath, []byte(req.Content), 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, fmt.Sprintf("Failed to write file: %v", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": fmt.Sprintf("Local config saved to %s", h.localFilePath),
	})
}

// applyConfigMap creates the ConfigMap, or updates it if it already exists.
func (h *Handler) applyConfigMap(ctx context.Context, content string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	configMaps := h.kubeClient.CoreV1().ConfigMaps(h.namespace)

	cm, err := configMaps.Get(ctx, h.configMapName, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		cm = &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      h.configMapName,
				Namespace: h.namespace,
				Labels:    map[string]string{"app": "introspect"},
			},
			Data: map[string]string{configFileName: content},
		}
		_, err = configMaps.Create(ctx, cm, metav1.CreateOptions{})
		return err
	}
	if err != nil {
		return err
	}

	if cm.Data == nil {
		cm.Data = make(map[string]string)
	}
	cm.Data[configFileName] = content
	_, err = configMaps.Update(ctx, cm, metav1.UpdateOptions{})
	return err
}

// watchConfig watches the *directory* containing the config file.
//
// Why the directory? Kubernetes updates a mounted ConfigMap by writing a new
// hidden directory and atomically switching the "..data" symlink to it. The
// old file is never written to, so a watch on the file alone would miss it.
func (h *Handler) watchConfig(ctx context.Context) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		logger.Log.Error(err, "[dynconfig] setup fsnotify watcher")
		return
	}
	defer watcher.Close()

	dir := filepath.Dir(h.localFilePath)
	if err := watcher.Add(dir); err != nil {
		logger.Log.Info("[dynconfig] cannot watch config directory", "dir", dir, "error", err.Error())
		return
	}
	logger.Log.Info("[dynconfig] watching", "dir", dir)

	for {
		select {
		case e, ok := <-watcher.Events:
			if !ok {
				return
			}
			name := filepath.Base(e.Name)
			if name != configFileName && name != "..data" {
				continue // some other file in the same directory
			}
			logger.Log.Info("[dynconfig] fsnotify event detected", "op", e.Op.String(), "file", e.Name)

			// Editors often write a file in several steps; give them a moment.
			time.Sleep(50 * time.Millisecond)
			h.handleFileChanged(e.Op.String(), name)

		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			logger.Log.Error(err, "[dynconfig] watcher error")

		case <-ctx.Done():
			return
		}
	}
}

// handleFileChanged reloads the config, records the event and tells all browsers.
func (h *Handler) handleFileChanged(op, file string) {
	h.readCurrentState()

	evt := FsEvent{
		ID:        time.Now().UnixNano(),
		Timestamp: time.Now().Format("15:04:05"),
		Op:        op,
		File:      file,
		Message:   fmt.Sprintf("Event %s on %s", op, file),
	}
	h.mu.Lock()
	h.eventLog = append(h.eventLog, evt)
	if len(h.eventLog) > maxEvents {
		h.eventLog = h.eventLog[len(h.eventLog)-maxEvents:]
	}
	h.mu.Unlock()

	if b, err := json.Marshal(h.stateMessage("fsnotify", &evt)); err == nil {
		_ = h.melody.Broadcast(b)
	}
}

// readCurrentState re-reads the config file from disk.
func (h *Handler) readCurrentState() {
	if err := h.config.ReadInConfig(); err != nil {
		logger.Log.Info("[dynconfig] config file not readable", "error", err.Error())
		return
	}
	raw, err := os.ReadFile(h.config.ConfigFileUsed())
	if err != nil {
		logger.Log.Error(err, "[dynconfig] reading config file")
		return
	}
	var parsed map[string]any
	if err := h.config.Unmarshal(&parsed); err != nil {
		logger.Log.Error(err, "[dynconfig] parsing config file")
		return
	}

	h.mu.Lock()
	h.rawContent = string(raw)
	h.example = parsed
	h.mu.Unlock()
}

// stateMessage builds a snapshot of the current state.
// For "init" messages it includes the whole event log.
func (h *Handler) stateMessage(msgType string, evt *FsEvent) StateMessage {
	h.mu.RLock()
	defer h.mu.RUnlock()

	configJSON, err := json.MarshalIndent(h.example, "", "  ")
	if err != nil {
		configJSON = []byte("{}")
	}
	msg := StateMessage{
		Type:          msgType,
		RawContent:    h.rawContent,
		ConfigJSON:    string(configJSON),
		ConfigMapName: h.configMapName,
		Namespace:     h.namespace,
		InCluster:     h.kubeClient != nil,
		Event:         evt,
	}
	if msgType == "init" {
		msg.Events = append([]FsEvent(nil), h.eventLog...) // copy while locked
	}
	return msg
}

// Close implements handler.Closer.
func (h *Handler) Close() error {
	return h.melody.Close()
}

// Ensure Handler implements handler.Handler and handler.Closer.
var (
	_ handler.Handler = (*Handler)(nil)
	_ handler.Closer  = (*Handler)(nil)
)
