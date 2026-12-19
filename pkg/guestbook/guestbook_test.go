package guestbook

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/viper"
	"github.com/vasu1124/introspect/pkg/assets"
)

func TestMain(m *testing.M) {
	assets.TemplateDir = "../../tmpl"
	os.Exit(m.Run())
}

// fakeBackend is an in-memory Backend, so tests need no etcd or Valkey.
type fakeBackend struct {
	mu      sync.Mutex
	entries []Entry
	closed  bool
}

func (f *fakeBackend) Insert(_ context.Context, e Entry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append([]Entry{e}, f.entries...)
	return nil
}

func (f *fakeBackend) Entries(context.Context) ([]Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Entry(nil), f.entries...), nil
}

func (f *fakeBackend) Close() error { f.closed = true; return nil }

func newTestHandler(b Backend) (*Handler, *http.ServeMux) {
	h := &Handler{config: viper.New(), backend: b, dbtype: "etcd"}
	mux := http.NewServeMux()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // stop the config watcher immediately; we don't need it here
	h.RegisterRoutes(mux, ctx)
	return h, mux
}

func TestAddAndShowEntry(t *testing.T) {
	fake := &fakeBackend{}
	_, mux := newTestHandler(fake)

	form := url.Values{"name": {"Ada"}, "comment": {"Hello Kubernetes"}}
	req := httptest.NewRequest(http.MethodPost, "/guestbook", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 after POST, got %d", rr.Code)
	}
	if len(fake.entries) != 1 {
		t.Fatalf("expected 1 stored entry, got %d", len(fake.entries))
	}

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/guestbook", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "Hello Kubernetes") {
		t.Error("page should show the new entry")
	}
}

func TestEmptyEntryIsIgnored(t *testing.T) {
	fake := &fakeBackend{}
	_, mux := newTestHandler(fake)

	req := httptest.NewRequest(http.MethodPost, "/guestbook", strings.NewReader("name=&comment="))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	mux.ServeHTTP(httptest.NewRecorder(), req)

	if len(fake.entries) != 0 {
		t.Error("empty entries must not be stored")
	}
}

func TestPageRendersWithoutBackend(t *testing.T) {
	_, mux := newTestHandler(nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/guestbook", nil))
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 even when disconnected, got %d", rr.Code)
	}
}

func TestSwitchToUnknownBackendKeepsCurrent(t *testing.T) {
	fake := &fakeBackend{}
	h, _ := newTestHandler(fake)

	if err := h.SwitchBackend("mysql"); err == nil {
		t.Error("expected an error for an unknown backend")
	}
	if b, _ := h.current(); b != fake || fake.closed {
		t.Error("the current backend must stay active and open")
	}
}

// useConfig makes content the config file for this test. It also writes a user
// name and password: with those, the etcd client logs in while connecting.
func useConfig(t *testing.T, content string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, data := range map[string]string{
		"etc/config/config.json": content,
		"etc/secret/username":    "root",
		"etc/secret/password":    "test",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Nothing listens on port 1, so logging in to etcd takes the full 5 seconds.
func TestNewDoesNotWaitForTheDatabase(t *testing.T) {
	useConfig(t, `{"DBtype": "etcd", "Endpoints": ["127.0.0.1:1"], "DialTimeout": 5000000000}`)

	start := time.Now()
	h := New()
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("New took %v, it must not wait for the database", took)
	}
	if b, _ := h.current(); b != nil {
		t.Error("expected no backend yet")
	}
}

// Run with -race: the UI may switch the backend while the config is reloaded.
func TestSwitchWhileReloading(t *testing.T) {
	useConfig(t, `{"DBtype": "valkey", "ValkeyAddr": "127.0.0.1:1"}`)
	h := New()

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(h.reloadConfig)
		wg.Go(func() { _ = h.SwitchBackend("valkey") }) // fails, nothing listens there
	}
	wg.Wait()
}
