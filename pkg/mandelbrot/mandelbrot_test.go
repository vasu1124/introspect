package mandelbrot

import (
	"bytes"
	"context"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFormFloat(t *testing.T) {
	tests := []struct {
		in   string
		def  float64
		want float64
	}{
		{"", 1.5, 1.5},    // missing -> default
		{"abc", 1.5, 1.5}, // not a number -> default (used to return 0)
		{"NaN", 1.5, 1.5}, // NaN -> default
		{"-0.25", 1.5, -0.25},
		{"3", 0, 3},
	}
	for _, tt := range tests {
		if got := formFloat(tt.in, tt.def); got != tt.want {
			t.Errorf("formFloat(%q, %v) = %v, want %v", tt.in, tt.def, got, tt.want)
		}
	}
}

func TestEscape(t *testing.T) {
	if got := escape(0, 200); got != 255 {
		t.Errorf("0 is inside the set, want black (255), got %d", got)
	}
	if got := escape(complex(2, 2), 200); got != 0 {
		t.Errorf("2+2i escapes immediately, want 0, got %d", got)
	}
}

func get(t *testing.T, url string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	New().RegisterRoutes(mux, context.Background())
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, url, nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d", url, rr.Code)
	}
	return rr
}

func TestServePNG(t *testing.T) {
	rr := get(t, "/mandelbrot?iterations=10")
	img, err := png.Decode(rr.Body)
	if err != nil {
		t.Fatalf("not a PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != width || b.Dy() != height {
		t.Errorf("unexpected size %v", b)
	}
}

func TestServeGIFStepsAreClamped(t *testing.T) {
	// steps=100000 must not run forever: it is clamped to maxSteps.
	rr := get(t, "/mandelbrot?steps=100000&iterations=1")
	anim, err := gif.DecodeAll(bytes.NewReader(rr.Body.Bytes()))
	if err != nil {
		t.Fatalf("not a GIF: %v", err)
	}
	if want := maxSteps + 1; len(anim.Image) != want {
		t.Errorf("expected %d frames, got %d", want, len(anim.Image))
	}
}

// Rendering this GIF takes about a minute. It must stop soon after the client left.
func TestRenderStopsWhenClientDisconnects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/mandelbrot?steps=50&iterations=5000", nil).WithContext(ctx)
	rr := httptest.NewRecorder()

	start := time.Now()
	New().ServeHTTP(rr, req)

	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("still rendered for %v after the client disconnected", took)
	}
	if rr.Body.Len() != 0 {
		t.Error("expected no image for a disconnected client")
	}
}

// BenchmarkRender measures one full image: go test -bench=. ./pkg/mandelbrot
func BenchmarkRender(b *testing.B) {
	for b.Loop() {
		render(context.Background(), -1.8, -1.5, 1.2, 1.5, defaultIterations)
	}
}
