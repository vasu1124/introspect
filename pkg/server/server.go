// Package server runs the HTTP and HTTPS listeners and wires every feature
// handler (see handlers.go) into one http.ServeMux.
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/config"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
)

// shutdownTimeout is how long in-flight requests get to finish on shutdown.
const shutdownTimeout = 5 * time.Second

// Server serves all feature handlers.
type Server struct {
	config   *config.Config
	handlers []handler.Handler
}

// New creates a Server for the given handlers.
func New(cfg *config.Config, handlers ...handler.Handler) *Server {
	return &Server{config: cfg, handlers: handlers}
}

// Run serves HTTP (and HTTPS, if a TLS key exists) until ctx is cancelled,
// for example by Ctrl-C. Then it shuts down gracefully. It returns an error if
// it cannot listen, for example because the port is already in use.
func (s *Server) Run(ctx context.Context) error {
	// cancel stops the background work of the handlers if a listener fails.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	mux := http.NewServeMux()

	// Static routes. "/{$}" matches only "/" itself, so unknown paths get a 404.
	mux.HandleFunc("GET /{$}", serveMenu)
	mux.HandleFunc("GET /favicon.ico", assets.FaviconHandler)
	mux.Handle("GET /css/", assets.StaticHandler())
	mux.Handle("GET /metrics", promhttp.Handler())

	// Feature routes. Handlers that run background work (watchers, leader
	// election, ...) use ctx, so that work stops when the server stops.
	for _, h := range s.handlers {
		h.RegisterRoutes(mux, ctx)
	}

	// Every request passes through these, outermost first.
	root := Chain(mux, RecoverMiddleware, LoggingMiddleware, MetricsMiddleware)

	servers := []*http.Server{s.newHTTPServer(s.config.Port, root)}
	listenErrs := make(chan error, 2) // room for both listeners, so neither blocks
	go func() { listenErrs <- serve(servers[0], servers[0].ListenAndServe) }()

	if certFile, keyFile, ok := findTLSFiles(s.config.TLSDirs); ok {
		tlsSrv := s.newHTTPServer(s.config.SecurePort, root)
		servers = append(servers, tlsSrv)
		go func() {
			listenErrs <- serve(tlsSrv, func() error {
				return tlsSrv.ListenAndServeTLS(certFile, keyFile)
			})
		}()
	} else {
		logger.Log.Info("[server] no TLS key found, HTTPS disabled", "searched", s.config.TLSDirs)
	}

	var err error
	select {
	case <-ctx.Done():
	case err = <-listenErrs:
		cancel()
	}
	logger.Log.Info("[server] shutting down")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	for _, srv := range servers {
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Log.Error(err, "[server] graceful shutdown failed", "addr", srv.Addr)
		}
	}

	for _, h := range s.handlers {
		if closer, ok := h.(handler.Closer); ok {
			if err := closer.Close(); err != nil {
				logger.Log.Error(err, "[server] error closing handler", "name", h.Name())
			}
		}
	}
	return err
}

// findTLSFiles returns the certificate and key from the first directory that
// contains a server.key. ok is false if there is none.
func findTLSFiles(dirs []string) (certFile, keyFile string, ok bool) {
	for _, dir := range dirs {
		keyFile = filepath.Join(dir, "server.key")
		if _, err := os.Stat(keyFile); err == nil {
			return filepath.Join(dir, "server.crt"), keyFile, true
		}
	}
	return "", "", false
}

func (s *Server) newHTTPServer(port int, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           h,
		ReadHeaderTimeout: s.config.ReadTimeout,
		ReadTimeout:       s.config.ReadTimeout,
		WriteTimeout:      s.config.WriteTimeout,
		IdleTimeout:       s.config.IdleTimeout,
	}
}

// serve runs listen (ListenAndServe or ListenAndServeTLS) until the server is
// shut down. It returns nil after a normal shutdown.
func serve(srv *http.Server, listen func() error) error {
	logger.Log.Info("[server] listening", "addr", srv.Addr)
	if err := listen(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listening on %s: %w", srv.Addr, err)
	}
	return nil
}

func serveMenu(w http.ResponseWriter, r *http.Request) {
	data := struct{ assets.CommonData }{assets.Common()}
	if err := assets.ExecuteTemplate(w, "menu.html", data); err != nil {
		logger.Log.Error(err, "[server] executing menu template")
	}
}
