package server

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vasu1124/introspect/pkg/config"
)

func TestRunFailsWhenPortIsInUse(t *testing.T) {
	occupied, err := net.Listen("tcp", ":0") // the system picks a free port
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	cfg := &config.Config{Port: occupied.Addr().(*net.TCPAddr).Port}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := New(cfg).Run(ctx); err == nil {
		t.Error("expected an error because the port is in use")
	}
}

func TestRunStopsWithoutErrorWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := New(&config.Config{}).Run(ctx); err != nil { // port 0: any free port
		t.Errorf("expected a clean shutdown, got %v", err)
	}
}

func TestFindTLSFiles(t *testing.T) {
	empty, mounted := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(mounted, "server.key"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	// Like in a pod: nothing in the working directory, but a mounted Secret.
	cert, key, ok := findTLSFiles([]string{empty, mounted})
	if !ok || cert != filepath.Join(mounted, "server.crt") || key != filepath.Join(mounted, "server.key") {
		t.Errorf("expected the files in %s, got %q, %q, %v", mounted, cert, key, ok)
	}

	if _, _, ok := findTLSFiles([]string{empty}); ok {
		t.Error("expected ok=false without a server.key")
	}
}
