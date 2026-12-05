package election

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/vasu1124/introspect/pkg/assets"
)

func TestMain(m *testing.M) {
	assets.TemplateDir = "../../tmpl"
	os.Exit(m.Run())
}

// Without a cluster there is no elector. The page must still render, and
// RegisterRoutes must not start (and crash) a nil elector.
func TestPageWithoutCluster(t *testing.T) {
	h := &Handler{hostname: "pod-1"}
	mux := http.NewServeMux()
	h.RegisterRoutes(mux, context.Background())

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/election", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "pod-1") {
		t.Error("page should show this pod's hostname")
	}
}
