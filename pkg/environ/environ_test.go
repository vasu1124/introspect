package environ

import (
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/vasu1124/introspect/pkg/assets"
)

func TestMain(m *testing.M) {
	assets.TemplateDir = "../../tmpl"
	os.Exit(m.Run())
}

// Many requests at once must count correctly. Run with -race to also catch
// unsynchronized access to the counter.
func TestConcurrentHitsAreCounted(t *testing.T) {
	h := New()
	const n = 20

	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/environ", nil))
			if rr.Code != http.StatusOK {
				t.Errorf("expected 200, got %d", rr.Code)
			}
		})
	}
	wg.Wait()

	if got := h.hits.Load(); got != n {
		t.Errorf("expected %d hits, got %d", n, got)
	}
}
