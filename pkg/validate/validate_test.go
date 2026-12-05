package validate

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/vasu1124/introspect/pkg/assets"
	admission "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stypes "k8s.io/apimachinery/pkg/types"
)

func TestMain(m *testing.M) {
	assets.TemplateDir = "../../tmpl"
	os.Exit(m.Run())
}

func newMux(h *Handler) *http.ServeMux {
	mux := http.NewServeMux()
	h.RegisterRoutes(mux, context.Background())
	return mux
}

// admissionRequest builds the JSON the Kubernetes API server would send.
func admissionRequest(t *testing.T, uid string, images ...string) []byte {
	t.Helper()
	pod := corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "mypod", Namespace: "default"}}
	for _, img := range images {
		pod.Spec.Containers = append(pod.Spec.Containers, corev1.Container{Name: "c", Image: img})
	}
	raw, err := json.Marshal(pod)
	if err != nil {
		t.Fatal(err)
	}
	review := admission.AdmissionReview{
		TypeMeta: metav1.TypeMeta{Kind: "AdmissionReview", APIVersion: "admission.k8s.io/v1"},
		Request: &admission.AdmissionRequest{
			UID:       k8stypes.UID("uid-" + uid),
			Name:      "mypod",
			Namespace: "default",
			Object:    runtime.RawExtension{Raw: raw},
		},
	}
	body, err := json.Marshal(review)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// postReview sends body to the webhook and returns the decoded response.
func postReview(t *testing.T, mux http.Handler, body []byte) *admission.AdmissionResponse {
	t.Helper()
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/validate", bytes.NewReader(body)))
	if rr.Code != http.StatusOK {
		t.Fatalf("webhook must always answer 200, got %d", rr.Code)
	}
	var out admission.AdmissionReview
	if err := json.NewDecoder(rr.Body).Decode(&out); err != nil {
		t.Fatalf("response is not an AdmissionReview: %v", err)
	}
	if out.Response == nil {
		t.Fatal("response has no Response field")
	}
	return out.Response
}

func TestWebhookAllowsMatchingImages(t *testing.T) {
	h := New()
	h.pattern = mustCompile(t, "^nginx")
	mux := newMux(h)

	resp := postReview(t, mux, admissionRequest(t, "1", "nginx:1.27", "nginx:alpine"))
	if !resp.Allowed {
		t.Errorf("expected allowed, got denied: %v", resp.Result)
	}
	if resp.UID != "uid-1" {
		t.Errorf("response UID must echo the request UID, got %q", resp.UID)
	}
}

func TestWebhookDeniesNonMatchingImage(t *testing.T) {
	h := New()
	h.pattern = mustCompile(t, "^nginx")
	mux := newMux(h)

	resp := postReview(t, mux, admissionRequest(t, "2", "nginx:1.27", "busybox"))
	if resp.Allowed {
		t.Error("expected denied")
	}
	if resp.Result == nil || !strings.Contains(resp.Result.Message, "busybox") {
		t.Errorf("deny message should name the image, got %v", resp.Result)
	}
}

func TestWebhookBadJSONIsDeniedNotPanic(t *testing.T) {
	mux := newMux(New())
	resp := postReview(t, mux, []byte("not json"))
	if resp.Allowed {
		t.Error("bad input must be denied")
	}
}

func TestInvalidRegexpIsRejected(t *testing.T) {
	h := New()
	mux := newMux(h)

	form := url.Values{"Regexp": {"[unclosed"}}
	req := httptest.NewRequest(http.MethodPost, "/validate/regexp", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
	if h.pattern.String() != ".*" {
		t.Errorf("pattern must stay unchanged, got %q", h.pattern.String())
	}
}

func TestValidRegexpIsStoredAndShown(t *testing.T) {
	h := New()
	mux := newMux(h)

	form := url.Values{"Regexp": {"^nginx"}}
	req := httptest.NewRequest(http.MethodPost, "/validate/regexp", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect, got %d", rr.Code)
	}

	// A decision should then show up on the UI page.
	postReview(t, mux, admissionRequest(t, "3", "busybox"))

	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/validate", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("UI: expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	for _, want := range []string{"^nginx", "uid-3", "mypod", "Denied"} {
		if !strings.Contains(body, want) {
			t.Errorf("UI page should contain %q", want)
		}
	}
}

func TestReviewHistoryIsBounded(t *testing.T) {
	h := New()
	for range maxReviews + 5 {
		h.remember(Review{UID: "x"})
	}
	if len(h.reviews) != maxReviews {
		t.Errorf("expected %d reviews, got %d", maxReviews, len(h.reviews))
	}
}

func mustCompile(t *testing.T, expr string) *regexp.Regexp {
	t.Helper()
	re, err := regexp.Compile(expr)
	if err != nil {
		t.Fatal(err)
	}
	return re
}
