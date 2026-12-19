// Package config holds the single configuration struct for introspect.
//
// Values are filled in this order (later wins):
// defaults below -> .introspect.yaml -> INTROSPECTENV_* env vars -> CLI flags.
// The wiring lives in cmd/introspect/root.go.
package config

import "time"

// Config struct
type Config struct {
	Port        int
	SecurePort  int
	LogLevel    string
	Development bool

	TLSDirs      []string // searched in this order for server.crt and server.key
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// Default configuration
var Default = &Config{
	Port:        9090,
	SecurePort:  9443,
	LogLevel:    "info",
	Development: false,

	// Local run first, then where Kubernetes mounts the Secret in a pod.
	TLSDirs:      []string{"etc/tls", "/etc/tls"},
	ReadTimeout:  30 * time.Second,
	WriteTimeout: 30 * time.Second,
	IdleTimeout:  60 * time.Second,
}
