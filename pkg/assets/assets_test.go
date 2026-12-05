package assets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExecuteTemplate(t *testing.T) {
	TemplateDir = "../../tmpl"

	rr := httptest.NewRecorder()
	if err := ExecuteTemplate(rr, "menu.html", struct{ CommonData }{Common()}); err != nil {
		t.Fatal(err)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("unexpected content type %q", ct)
	}
}

func TestMissingTemplateGives500(t *testing.T) {
	TemplateDir = "../../tmpl"

	rr := httptest.NewRecorder()
	if err := ExecuteTemplate(rr, "does-not-exist.html", nil); err == nil {
		t.Error("expected an error")
	}
	if rr.Code != http.StatusInternalServerError {
		t.Errorf("expected 500, got %d", rr.Code)
	}
}

func TestStaticHandlerRejectsTraversal(t *testing.T) {
	StaticDir = "../../css"
	h := StaticHandler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/css/switch.css", nil))
	if rr.Code != http.StatusOK {
		t.Errorf("expected 200 for switch.css, got %d", rr.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/css/x", nil)
	req.URL.Path = "/css/../go.mod"
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code == http.StatusOK {
		t.Error("path traversal must not serve files outside StaticDir")
	}
}
