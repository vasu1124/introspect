// Package mandelbrot renders Mandelbrot fractals. Rendering is deliberately
// CPU-heavy: it is the load generator for the Horizontal Pod Autoscaler demo.
//
//	/mandelbrot                     one PNG image
//	/mandelbrot?steps=10            animated GIF zooming in over 10 frames
//	/mandelbrot?iterations=1000     more iterations = more CPU per request
//	/mandelbrot/view                the UI page
package mandelbrot

import (
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
)

const (
	width, height     = 512, 512
	defaultIterations = 200
	maxIterations     = 5000 // upper bounds protect the server from
	maxSteps          = 50   // a single request that never finishes
)

var (
	requestCount = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "mandelbrot_requests_total",
			Help: "Total number of requests to mandelbrot endpoint",
		},
		[]string{"proto"},
	)
	requestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "mandelbrot_request_duration_seconds",
			Help:    "Request duration for mandelbrot endpoint",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"proto"},
	)
)

// palette maps "how many iterations until the point escaped" to a color.
// Index 255 is black and is used for points inside the Mandelbrot set.
var palette = func() color.Palette {
	const contrast = 15
	p := make(color.Palette, 256)
	for i := range 255 {
		c := 255 - contrast*uint8(i) // uint8 wraps around, giving color bands
		r, g, b := color.YCbCrToRGB(255, c, c)
		p[i] = color.RGBA{r, g, b, 255}
	}
	p[255] = color.Black
	return p
}()

// Handler implements handler.Handler for the mandelbrot endpoint.
type Handler struct{}

// New creates a new mandelbrot handler.
func New() *Handler {
	return &Handler{}
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "mandelbrot"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("GET /mandelbrot/view", h.ServeView)
	mux.Handle("GET /mandelbrot", h)
	logger.Log.Info("[mandelbrot] registered /mandelbrot/view and /mandelbrot")
}

// ServeHTTP renders a PNG, or an animated GIF if ?steps= is given.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() {
		requestCount.WithLabelValues(r.Proto).Inc()
		requestDuration.WithLabelValues(r.Proto).Observe(time.Since(start).Seconds())
	}()

	q := r.URL.Query()
	xmin := formFloat(q.Get("xmin"), -1.8)
	ymin := formFloat(q.Get("ymin"), -1.5)
	xmax := formFloat(q.Get("xmax"), 1.2)
	ymax := formFloat(q.Get("ymax"), 1.5)
	iterations := clamp(int(formFloat(q.Get("iterations"), defaultIterations)), 1, maxIterations)

	if !q.Has("steps") {
		w.Header().Set("Content-Type", "image/png")
		img := render(r.Context(), xmin, ymin, xmax, ymax, iterations)
		if img == nil {
			return // nobody is waiting for the image any more
		}
		if err := png.Encode(w, img); err != nil {
			logger.Log.Error(err, "[mandelbrot] encoding png")
		}
		return
	}

	// Animated zoom from the full view towards the target (xf*, yf*).
	xfmin := formFloat(q.Get("xfmin"), -1.110)
	yfmin := formFloat(q.Get("yfmin"), 0.228)
	xfmax := formFloat(q.Get("xfmax"), -1.106)
	yfmax := formFloat(q.Get("yfmax"), 0.232)
	steps := clamp(int(formFloat(q.Get("steps"), 10)), 1, maxSteps)

	anim := &gif.GIF{}
	for i := 0; i <= steps; i++ {
		// tanh makes the zoom fast at first and slow near the target.
		t := math.Tanh(4 * float64(i) / float64(steps))
		frame := render(r.Context(),
			xmin+(xfmin-xmin)*t,
			ymin+(yfmin-ymin)*t,
			xmax+(xfmax-xmax)*t,
			ymax+(yfmax-ymax)*t,
			iterations)
		if frame == nil {
			return
		}
		anim.Image = append(anim.Image, frame)
		anim.Delay = append(anim.Delay, 50) // in 1/100 s
	}

	w.Header().Set("Content-Type", "image/gif")
	if err := gif.EncodeAll(w, anim); err != nil {
		logger.Log.Error(err, "[mandelbrot] encoding gif")
	}
}

// ServeView serves the mandelbrot UI page.
func (h *Handler) ServeView(w http.ResponseWriter, r *http.Request) {
	data := struct{ assets.CommonData }{assets.Common()}
	if err := assets.ExecuteTemplate(w, "mandelbrot.html", data); err != nil {
		logger.Log.Error(err, "[mandelbrot] executing template")
	}
}

// formFloat parses s, falling back to def if s is empty or not a number.
func formFloat(s string, def float64) float64 {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return def
	}
	return f
}

func clamp(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

// render draws the region [xmin,xmax] x [ymin,ymax] of the complex plane.
// It returns nil if ctx is cancelled, which happens when the client disconnects.
// Without that check, the server would keep computing an image nobody gets.
func render(ctx context.Context, xmin, ymin, xmax, ymax float64, iterations int) *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	for py := range height {
		if ctx.Err() != nil {
			return nil
		}
		y := float64(py)/height*(ymax-ymin) + ymin
		for px := range width {
			x := float64(px)/width*(xmax-xmin) + xmin
			img.SetColorIndex(px, py, escape(complex(x, y), iterations))
		}
	}
	return img
}

// escape iterates v = v² + c and returns the palette index for point c:
// the iteration at which |v| exceeded 2, or 255 (black) if it never did.
func escape(c complex128, iterations int) uint8 {
	var v complex128
	for n := range iterations {
		v = v*v + c
		// |v| > 2  is the same as  |v|² > 4, which avoids a square root.
		if real(v)*real(v)+imag(v)*imag(v) > 4 {
			return uint8(n % 255)
		}
	}
	return 255
}

// Ensure Handler implements handler.Handler.
var _ handler.Handler = (*Handler)(nil)
