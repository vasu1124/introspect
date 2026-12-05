// Package healthz demonstrates Kubernetes liveness and readiness probes.
//
//	/healthz     liveness:  ?die makes it fail (500) -> kubelet restarts the container
//	/healthzr    readiness: ?die makes it fail (503) -> pod is removed from the Service
//	             ?live makes either one healthy again
//	/healthz/ui  a page that shows every probe call live (via /healthzws)
//
// probeconfig.go reads the probe settings from this pod's own manifest.
package healthz

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/olahol/melody"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
)

// maxLogs is how many probe log entries are kept for the UI.
const maxLogs = 100

// ProbeLog represents a structured log entry for a liveness or readiness probe event.
type ProbeLog struct {
	ID         int64  `json:"id"`
	Timestamp  string `json:"timestamp"`
	Type       string `json:"type"`       // "liveness" or "readiness"
	Probe      string `json:"probe"`      // "Liveness (/healthz)" or "Readiness (/healthzr)"
	Method     string `json:"method"`     // "GET", "LOG", etc.
	Path       string `json:"path"`       // "/healthz" or "/healthzr"
	Query      string `json:"query"`      // e.g. "live", "die", or ""
	Status     int    `json:"status"`     // 200, 500, 503
	StatusText string `json:"statusText"` // "OK", "Internal Server Error", "Service Unavailable"
	RemoteIP   string `json:"remoteIp"`   // client IP/addr
	UserAgent  string `json:"userAgent"`  // kube-probe/1.28, curl, browser...
	Duration   string `json:"duration"`   // latency string
	Message    string `json:"message"`    // log message text
	Level      string `json:"level"`      // "INFO", "WARN", "ERROR"
}

// WebSocketMessage represents the payload sent over WebSocket to clients.
type WebSocketMessage struct {
	Type            string       `json:"type"` // "init", "log", "status"
	Log             *ProbeLog    `json:"log,omitempty"`
	Logs            []ProbeLog   `json:"logs,omitempty"`
	LivenessStatus  int          `json:"livenessStatus"`
	ReadinessStatus int          `json:"readinessStatus"`
	ProbeConfig     *ProbeConfig `json:"probeConfig,omitempty"`
}

// Handler implements handler.Handler and handler.Closer for the healthz endpoints.
type Handler struct {
	melody         *melody.Melody
	unsubscribeLog func()

	mu          sync.RWMutex // protects the fields below
	statusl     int          // liveness status code
	statusr     int          // readiness status code
	logs        []ProbeLog
	probeConfig *ProbeConfig
}

// New creates a new healthz handler.
func New() *Handler {
	h := &Handler{
		statusl:     http.StatusOK,
		statusr:     http.StatusOK,
		logs:        make([]ProbeLog, 0, maxLogs),
		melody:      melody.New(),
		probeConfig: defaultProbeConfig(),
	}

	// Send the current state to every newly connected browser.
	h.melody.HandleConnect(func(s *melody.Session) {
		h.mu.RLock()
		msg := WebSocketMessage{
			Type:            "init",
			Logs:            append([]ProbeLog(nil), h.logs...), // copy while locked
			LivenessStatus:  h.statusl,
			ReadinessStatus: h.statusr,
		}
		h.mu.RUnlock()
		msg.ProbeConfig = h.getProbeConfig()

		if b, err := json.Marshal(msg); err == nil {
			_ = s.Write(b)
		}
	})

	h.unsubscribeLog = logger.Subscribe(isProbeLog, h.onLogEntry)

	return h
}

// isProbeLog selects log lines about probes, e.g. "[healthz] something failed".
// The bare "[healthz]"/"[healthzr]" lines are skipped: handleProbe already
// records those requests itself.
func isProbeLog(message string) bool {
	if message == "[healthz]" || message == "[healthzr]" {
		return false
	}
	return strings.Contains(message, "[healthz]") || strings.Contains(message, "[healthzr]")
}

// onLogEntry shows a probe-related log line in the UI feed.
func (h *Handler) onLogEntry(entry logger.LogEntry) {
	probeType, probeLabel, path := "liveness", "Liveness (/healthz)", "/healthz"
	if strings.Contains(entry.Message, "[healthzr]") {
		probeType, probeLabel, path = "readiness", "Readiness (/healthzr)", "/healthzr"
	}

	level := strings.ToUpper(entry.Level)
	status := http.StatusOK
	switch level {
	case "ERROR", "DPANIC", "PANIC", "FATAL":
		status = http.StatusInternalServerError
	case "WARN":
		status = http.StatusServiceUnavailable
	}

	h.appendAndBroadcast(ProbeLog{
		ID:         time.Now().UnixNano(),
		Timestamp:  entry.Time.Format("15:04:05.000"),
		Type:       probeType,
		Probe:      probeLabel,
		Method:     "LOG",
		Path:       path,
		Status:     status,
		StatusText: level,
		Message:    entry.Message,
		Level:      level,
	})
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "healthz"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("/healthz", h.handleHealthz)
	mux.HandleFunc("/healthzr", h.handleHealthzr)
	mux.HandleFunc("GET /healthz/ui", h.handleHealthzUI)
	mux.HandleFunc("GET /healthzws", func(w http.ResponseWriter, r *http.Request) {
		_ = h.melody.HandleRequest(w, r)
	})

	// Best-effort: resolve probe timing from this pod's manifest so the UI
	// reflects the real livenessProbe/readinessProbe configuration.
	h.loadProbeConfig(ctx)

	logger.Log.Info("[healthz] registered /healthz, /healthzr, /healthz/ui, and /healthzws")
}

// getProbeConfig returns the current probe timing config (thread-safe).
func (h *Handler) getProbeConfig() *ProbeConfig {
	h.mu.RLock()
	defer h.mu.RUnlock()
	cfg := *h.probeConfig
	return &cfg
}

// handleHealthz handles the liveness check endpoint.
// Query params: ?die (sets 500), ?live (sets 200)
func (h *Handler) handleHealthz(w http.ResponseWriter, r *http.Request) {
	h.handleProbe(w, r, "liveness", &h.statusl, http.StatusInternalServerError)
}

// handleHealthzr handles the readiness check endpoint.
// Query params: ?die (sets 503), ?live (sets 200)
func (h *Handler) handleHealthzr(w http.ResponseWriter, r *http.Request) {
	h.handleProbe(w, r, "readiness", &h.statusr, http.StatusServiceUnavailable)
}

// handleProbe answers a probe with the current *status, after applying
// ?die (set it to failStatus) or ?live (set it back to 200).
// status points at h.statusl or h.statusr; it is only touched under h.mu.
func (h *Handler) handleProbe(w http.ResponseWriter, r *http.Request, probeType string, status *int, failStatus int) {
	start := time.Now()
	tag, label := "[healthz]", "Liveness"
	if probeType == "readiness" {
		tag, label = "[healthzr]", "Readiness"
	}

	q := r.URL.Query()
	action := ""
	h.mu.Lock()
	switch {
	case q.Has("die"):
		*status, action = failStatus, "die"
	case q.Has("live"):
		*status, action = http.StatusOK, "live"
	}
	code := *status
	h.mu.Unlock()

	logger.Log.Info(tag, "status", code)

	w.WriteHeader(code)
	_, _ = fmt.Fprintf(w, "Status: %d", code)

	msg := fmt.Sprintf("%s %s probe check: %d %s", tag, label, code, http.StatusText(code))
	if action != "" {
		msg += fmt.Sprintf(" (?%s)", action)
	}
	h.recordProbe(probeType, r.Method, r.URL.Path, r.URL.RawQuery, r.RemoteAddr, r.UserAgent(), code, time.Since(start), msg)
}

func (h *Handler) recordProbe(probeType string, method, path, query, remote, userAgent string, status int, duration time.Duration, msgText string) {
	level := "INFO"
	if status >= 500 {
		level = "ERROR"
	} else if status >= 400 {
		level = "WARN"
	}

	probeLabel := "Liveness (/healthz)"
	if probeType == "readiness" {
		probeLabel = "Readiness (/healthzr)"
	}

	statusText := http.StatusText(status)
	if statusText == "" {
		statusText = fmt.Sprintf("HTTP %d", status)
	}

	if userAgent == "" {
		userAgent = "unknown"
	}

	logItem := ProbeLog{
		ID:         time.Now().UnixNano(),
		Timestamp:  time.Now().Format("15:04:05.000"),
		Type:       probeType,
		Probe:      probeLabel,
		Method:     method,
		Path:       path,
		Query:      query,
		Status:     status,
		StatusText: statusText,
		RemoteIP:   remote,
		UserAgent:  userAgent,
		Duration:   duration.Round(time.Microsecond).String(),
		Message:    msgText,
		Level:      level,
	}

	h.appendAndBroadcast(logItem)
}

func (h *Handler) appendAndBroadcast(logItem ProbeLog) {
	h.mu.Lock()
	h.logs = append(h.logs, logItem)
	if len(h.logs) > maxLogs {
		h.logs = h.logs[len(h.logs)-maxLogs:]
	}
	lStatus := h.statusl
	rStatus := h.statusr
	h.mu.Unlock()

	msg := WebSocketMessage{
		Type:            "log",
		Log:             &logItem,
		LivenessStatus:  lStatus,
		ReadinessStatus: rStatus,
	}

	if b, err := json.Marshal(msg); err == nil {
		_ = h.melody.Broadcast(b)
	}
}

// handleHealthzUI serves the health check UI page.
func (h *Handler) handleHealthzUI(w http.ResponseWriter, r *http.Request) {
	data := struct {
		assets.CommonData
		LivenessStatus  int
		ReadinessStatus int
		RecentLogs      []ProbeLog
	}{
		CommonData:      assets.Common(),
		LivenessStatus:  h.getLivenessStatus(),
		ReadinessStatus: h.getReadinessStatus(),
		RecentLogs:      h.getRecentLogs(),
	}

	if err := assets.ExecuteTemplate(w, "healthz.html", data); err != nil {
		logger.Log.Error(err, "[healthz] executing template")
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// getLivenessStatus returns the current liveness status (thread-safe).
func (h *Handler) getLivenessStatus() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.statusl
}

// getReadinessStatus returns the current readiness status (thread-safe).
func (h *Handler) getReadinessStatus() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.statusr
}

// getRecentLogs returns a copy of recent probe logs (thread-safe).
func (h *Handler) getRecentLogs() []ProbeLog {
	h.mu.RLock()
	defer h.mu.RUnlock()
	logsCopy := make([]ProbeLog, len(h.logs))
	copy(logsCopy, h.logs)
	return logsCopy
}

// Close implements handler.Closer.
func (h *Handler) Close() error {
	if h.unsubscribeLog != nil {
		h.unsubscribeLog()
	}
	if h.melody != nil {
		_ = h.melody.Close()
	}
	return nil
}

// Ensure Handler implements handler.Handler and handler.Closer.
var (
	_ handler.Handler = (*Handler)(nil)
	_ handler.Closer  = (*Handler)(nil)
)
