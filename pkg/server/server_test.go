package server

import (
	"os"
	"path/filepath"
	"testing"
)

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
