// Package environ shows what a container can see about itself: environment
// variables, request headers, OS and network details. It also demonstrates
// custom Prometheus metrics.
package environ

import (
	"context"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/network"
	"github.com/vasu1124/introspect/pkg/osinfo"
	"github.com/vasu1124/introspect/pkg/version"
)

// Custom metrics, exported on /metrics. promauto registers them for us.
var (
	requestCount = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "environ_requests_total",
			Help: "Total number of requests to environ endpoint",
		},
		[]string{"proto"},
	)
	requestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "environ_request_duration_seconds",
			Help:    "Duration of environ requests in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"proto"},
	)
)

// Handler implements handler.Handler for the environ endpoint.
type Handler struct {
	// hits is read and written by many requests at once, so it must be atomic.
	hits atomic.Uint32
}

// New creates a new environ handler.
func New() *Handler {
	return &Handler{}
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "environ"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("/environ", h.ServeHTTP)
	logger.Log.Info("[environ] registered /environ")
}

// ServeHTTP handles the environ request.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	h.serveEnviron(w, r)

	requestCount.WithLabelValues(r.Proto).Inc()
	requestDuration.WithLabelValues(r.Proto).Observe(time.Since(start).Seconds())
}

func (h *Handler) serveEnviron(w http.ResponseWriter, r *http.Request) {
	hits := h.hits.Add(1)

	if err := r.ParseForm(); err != nil {
		logger.Log.Error(err, "[environ] ParseForm error")
	}

	envMap := make(map[string]string)
	for _, env := range os.Environ() {
		if key, value, ok := strings.Cut(env, "="); ok {
			envMap[key] = value
		}
	}

	requestMap := map[string][]string{
		"ContentLength":    {strconv.FormatInt(r.ContentLength, 10)},
		"Host":             {r.Host},
		"RemoteAddr":       {r.RemoteAddr},
		"Proto":            {r.Proto},
		"Method":           {r.Method},
		"Referer":          {r.Referer()},
		"RequestURI":       {r.RequestURI},
		"TransferEncoding": r.TransferEncoding,
	}

	v := version.Get()
	processMap := map[string]string{
		"GO ARCH":              runtime.GOARCH,
		"GO OS":                runtime.GOOS,
		"GO Version":           runtime.Version(),
		"GO NumCPU":            strconv.Itoa(runtime.NumCPU()),
		"GO NumGoroutine":      strconv.Itoa(runtime.NumGoroutine()),
		"Introspect Version":   v.GitVersion,
		"Introspect TreeState": v.GitTreeState,
		"Introspect Commit":    v.GitCommit,
		"Introspect BuildDate": v.BuildDate,
	}

	serverMap := map[string]string{
		"Machine Architecture": osinfo.Utsname.Machine,
		"Nodename":             osinfo.Utsname.Nodename,
	}

	data := struct {
		assets.CommonData
		Environment map[string]string
		Header      map[string][]string
		Form        map[string][]string
		Request     map[string][]string
		Process     map[string]string
		OS          map[string]string
		Server      map[string]string
		Counter     uint32
		Network     network.Data
	}{
		CommonData:  assets.Common(),
		Environment: envMap,
		Header:      r.Header,
		Form:        r.Form,
		Request:     requestMap,
		Process:     processMap,
		OS:          osinfo.OSrelease,
		Server:      serverMap,
		Counter:     hits,
		Network:     network.NetworkData,
	}

	if err := assets.ExecuteTemplate(w, "environ.html", data); err != nil {
		logger.Log.Error(err, "[environ] executing template")
	}
}

// Ensure Handler implements handler.Handler.
var _ handler.Handler = (*Handler)(nil)
