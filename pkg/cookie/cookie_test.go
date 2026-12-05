package cookie

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/vasu1124/introspect/pkg/assets"
)

func TestMain(m *testing.M) {
	assets.TemplateDir = "../../tmpl"
	os.Exit(m.Run())
}

func TestSetCookieRedirectsWith303(t *testing.T) {
	mux := http.NewServeMux()
	New().RegisterRoutes(mux, context.Background())

	form := url.Values{"cookie": {"flavour"}, "value": {"chocolate"}, "expiry": {"30"}}
	req := httptest.NewRequest(http.MethodPost, "/cookie", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusSeeOther {
		t.Errorf("expected 303 See Other, got %d", rr.Code)
	}
	cookies := rr.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "flavour" || cookies[0].Value != "chocolate" {
		t.Errorf("unexpected cookies: %v", cookies)
	}
}

func TestShowCookiesListsBrowserCookies(t *testing.T) {
	mux := http.NewServeMux()
	New().RegisterRoutes(mux, context.Background())

	req := httptest.NewRequest(http.MethodGet, "/cookie", nil)
	req.AddCookie(&http.Cookie{Name: "flavour", Value: "chocolate"})
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "chocolate") {
		t.Error("page should list the cookie value")
	}
}
