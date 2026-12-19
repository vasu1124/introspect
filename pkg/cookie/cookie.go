// Package cookie demonstrates HTTP cookies: the form sets one, and the page
// lists every cookie the browser sends back.
package cookie

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
)

// Handler implements handler.Handler for the cookie endpoint.
type Handler struct{}

// New creates a new cookie handler.
func New() *Handler {
	return &Handler{}
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "cookie"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("GET /cookie", h.showCookies)
	mux.HandleFunc("POST /cookie", h.setCookie)
	logger.Log.Info("[cookie] registered /cookie")
}

// setCookie handles the form: it sets the cookie, then redirects back.
func (h *Handler) setCookie(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("cookie")
	value := r.FormValue("value")
	if name != "" && value != "" {
		seconds, err := strconv.Atoi(r.FormValue("expiry"))
		if err != nil || seconds <= 0 {
			seconds = 60
		}
		http.SetCookie(w, &http.Cookie{
			Name:    name,
			Value:   value,
			Expires: time.Now().Add(time.Duration(seconds) * time.Second),
			// HttpOnly: JavaScript in the page cannot read the cookie.
			HttpOnly: true,
			// Lax: other sites cannot send it along with their own POST requests.
			SameSite: http.SameSiteLaxMode,
			// Secure: only send it over HTTPS. The demo also runs on plain HTTP,
			// where browsers may reject Secure cookies, so follow the connection.
			Secure: r.TLS != nil,
		})
	}

	// 303 See Other: "the POST worked, now GET this page".
	// (A 301 would be cached by the browser as a permanent redirect.)
	http.Redirect(w, r, "/cookie", http.StatusSeeOther)
}

// showCookies lists the cookies the browser sent with this request.
func (h *Handler) showCookies(w http.ResponseWriter, r *http.Request) {
	data := struct {
		assets.CommonData
		Cookie []*http.Cookie
	}{
		CommonData: assets.Common(),
		Cookie:     r.Cookies(),
	}

	if err := assets.ExecuteTemplate(w, "cookie.html", data); err != nil {
		logger.Log.Error(err, "[cookie] executing template")
	}
}

// Ensure Handler implements handler.Handler.
var _ handler.Handler = (*Handler)(nil)
