// Package guestbook is a small stateful app with two interchangeable storage
// backends (etcd and Valkey). It shows:
//   - a Backend interface with two implementations (etcd.go, valkey.go)
//   - reading credentials from mounted Secret files
//   - reloading a mounted ConfigMap when it changes (fsnotify)
package guestbook

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
)

// Backend is the interface for guestbook storage backends.
type Backend interface {
	Insert(ctx context.Context, entry Entry) error
	Entries(ctx context.Context) ([]Entry, error) // newest first
	Close() error
}

// Entry represents a guestbook entry.
type Entry struct {
	Date    time.Time `json:"date"`
	Name    string    `json:"name"`
	Comment string    `json:"comment"`
}

// Handler implements handler.Handler for the guestbook endpoint.
type Handler struct {
	username string // from etc/secret/username, mounted from a Secret
	password string // from etc/secret/password

	mu sync.RWMutex // protects the fields below
	// config is etc/config/config.json, mounted from a ConfigMap. It is never
	// modified, only replaced as a whole, so it can be used without the lock.
	config  *viper.Viper
	backend Backend // nil while not connected
	dbtype  string
}

// New creates a new guestbook handler. It only reads the configuration:
// connecting can take seconds, so watchConfig does that in the background.
func New() *Handler {
	h := &Handler{
		username: readSecret("username"),
		password: readSecret("password"),
		config:   viper.New(),
	}
	if err := h.loadConfig(); err != nil {
		logger.Log.Error(err, "[guestbook] cannot read config file")
	}
	return h
}

// readSecret reads etc/secret/<name> (local run) or /etc/secret/<name> (in a pod).
func readSecret(name string) string {
	for _, path := range []string{"etc/secret/" + name, "/etc/secret/" + name} {
		if b, err := os.ReadFile(path); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// loadConfig reads the config file into a new viper instance.
func (h *Handler) loadConfig() error {
	config := viper.New()
	config.SetConfigName("config")
	config.AddConfigPath("/etc/config/")
	config.AddConfigPath("./etc/config")
	if err := config.ReadInConfig(); err != nil {
		return err
	}

	h.mu.Lock()
	h.config = config
	h.mu.Unlock()
	return nil
}

// currentConfig returns the config that was loaded last.
func (h *Handler) currentConfig() *viper.Viper {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.config
}

// reloadConfig re-reads the config file and connects to the backend it names.
func (h *Handler) reloadConfig() {
	if err := h.loadConfig(); err != nil {
		logger.Log.Error(err, "[guestbook] cannot read config file")
		return
	}
	h.connect()
}

// connect connects to the backend named in the config.
func (h *Handler) connect() {
	dbtype := h.currentConfig().GetString("DBtype")
	if dbtype == "" {
		dbtype = "etcd"
	}
	if err := h.SwitchBackend(dbtype); err != nil {
		logger.Log.Error(err, "[guestbook] cannot connect", "type", dbtype)
	}
}

// SwitchBackend connects to the given backend type and makes it active.
func (h *Handler) SwitchBackend(dbtype string) error {
	// Connect first, *without* holding the lock: connecting can take seconds,
	// and meanwhile other requests should keep using the old backend.
	config := h.currentConfig()
	var (
		backend Backend
		err     error
	)
	switch dbtype {
	case "etcd":
		backend, err = newEtcdBackend(config, h.username, h.password)
	case "valkey":
		backend, err = newValkeyBackend(config)
	default:
		return fmt.Errorf("unknown backend %q", dbtype)
	}
	if err != nil {
		return err
	}

	// Now swap quickly under the lock.
	h.mu.Lock()
	old := h.backend
	h.backend = backend
	h.dbtype = dbtype
	h.mu.Unlock()

	if old != nil {
		if err := old.Close(); err != nil {
			logger.Log.Error(err, "[guestbook] closing old backend")
		}
	}
	logger.Log.Info("[guestbook] using backend", "type", dbtype)
	return nil
}

// current returns the active backend (may be nil) and its type.
func (h *Handler) current() (Backend, string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.backend, h.dbtype
}

// watchConfig connects to the backend, reloads the config when the file changes,
// and retries every minute while not connected. It stops when ctx is cancelled.
func (h *Handler) watchConfig(ctx context.Context) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		logger.Log.Error(err, "[guestbook] fsnotify error, config changes are ignored")
		h.connect()
		return
	}
	defer watcher.Close()

	if file := h.currentConfig().ConfigFileUsed(); file != "" {
		// Watch first, so a change made while we connect is not missed.
		if err := watcher.Add(file); err != nil {
			logger.Log.Error(err, "[guestbook] cannot watch config file", "file", file)
		}
		h.connect()
	}

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case e := <-watcher.Events:
			logger.Log.Info("[guestbook] config file changed", "file", e.Name, "op", e.Op.String())
			if e.Op.Has(fsnotify.Remove) {
				// Kubernetes replaces ConfigMap files; watch the new one.
				_ = watcher.Remove(e.Name)
				_ = watcher.Add(e.Name)
			}
			h.reloadConfig()
		case err := <-watcher.Errors:
			logger.Log.Error(err, "[guestbook] watcher error")
		case <-ticker.C:
			if backend, _ := h.current(); backend == nil {
				h.reloadConfig()
			}
		case <-ctx.Done():
			return
		}
	}
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "guestbook"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("GET /guestbook", h.showEntries)
	mux.HandleFunc("POST /guestbook", h.addEntry)
	mux.HandleFunc("POST /guestbook/switch", h.switchHandler)
	logger.Log.Info("[guestbook] registered /guestbook and /guestbook/switch")

	go h.watchConfig(ctx)
}

// showEntries renders the guestbook page.
func (h *Handler) showEntries(w http.ResponseWriter, r *http.Request) {
	backend, dbtype := h.current()

	var entries []Entry
	if backend != nil {
		var err error
		if entries, err = backend.Entries(r.Context()); err != nil {
			logger.Log.Error(err, "[guestbook] reading entries")
		}
	}

	data := struct {
		assets.CommonData
		Backend   string
		Connected bool
		Entries   []Entry
	}{
		CommonData: assets.Common(),
		Backend:    dbtype,
		Connected:  backend != nil,
		Entries:    entries,
	}

	if err := assets.ExecuteTemplate(w, "guestbook.html", data); err != nil {
		logger.Log.Error(err, "[guestbook] executing template")
	}
}

// addEntry stores a new entry, then redirects back to the page
// (so pressing reload does not submit the form twice).
func (h *Handler) addEntry(w http.ResponseWriter, r *http.Request) {
	name, comment := r.FormValue("name"), r.FormValue("comment")
	if backend, _ := h.current(); backend != nil && name != "" && comment != "" {
		entry := Entry{Date: time.Now(), Name: name, Comment: comment}
		if err := backend.Insert(r.Context(), entry); err != nil {
			logger.Log.Error(err, "[guestbook] insert error")
		}
	}
	http.Redirect(w, r, "/guestbook", http.StatusSeeOther)
}

// switchHandler handles the backend radio buttons.
func (h *Handler) switchHandler(w http.ResponseWriter, r *http.Request) {
	if err := h.SwitchBackend(r.FormValue("backend")); err != nil {
		logger.Log.Error(err, "[guestbook] switching backend")
		http.Error(w, "Error switching backend: "+err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/guestbook", http.StatusSeeOther)
}

// Close implements handler.Closer.
func (h *Handler) Close() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.backend != nil {
		return h.backend.Close()
	}
	return nil
}

// Ensure Handler implements handler.Handler and handler.Closer.
var (
	_ handler.Handler = (*Handler)(nil)
	_ handler.Closer  = (*Handler)(nil)
)
