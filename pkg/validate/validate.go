// Package validate is a Kubernetes validating admission webhook.
//
// The API server sends every new pod to POST /validate (see
// kubernetes/introspect/introspect-validatingwh.yaml). The pod is allowed
// only if every container image matches a regular expression, which you can
// change in the UI at /validate.
package validate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sync"

	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
	admission "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// maxReviews is how many recent admission decisions the UI shows.
const maxReviews = 20

// Review is one admission decision, as shown in the UI.
type Review struct {
	UID       string
	Namespace string
	Name      string
	Allowed   bool
}

// Handler implements handler.Handler for the validate endpoint.
type Handler struct {
	mu      sync.RWMutex
	pattern *regexp.Regexp // compiled once, when it is set
	reviews []Review       // newest first
}

// New creates a new validate handler that allows every image.
func New() *Handler {
	return &Handler{pattern: regexp.MustCompile(".*")}
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "validate"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("GET /validate", h.showUI)
	mux.HandleFunc("POST /validate/regexp", h.setRegexp)
	mux.HandleFunc("POST /validate", h.admit) // called by the Kubernetes API server
	logger.Log.Info("[validate] registered /validate")
}

// --- UI ---

func (h *Handler) showUI(w http.ResponseWriter, r *http.Request) {
	h.render(w, http.StatusOK, "")
}

func (h *Handler) setRegexp(w http.ResponseWriter, r *http.Request) {
	expr := r.FormValue("Regexp")
	re, err := regexp.Compile(expr)
	if err != nil {
		// Show the error on the page; keep the old pattern.
		h.render(w, http.StatusBadRequest, fmt.Sprintf("invalid regular expression: %v", err))
		return
	}

	h.mu.Lock()
	h.pattern = re
	h.mu.Unlock()
	logger.Log.Info("[validate] pattern updated", "regexp", expr)

	http.Redirect(w, r, "/validate", http.StatusSeeOther)
}

func (h *Handler) render(w http.ResponseWriter, status int, errMsg string) {
	h.mu.RLock()
	data := struct {
		assets.CommonData
		Regexp  string
		Reviews []Review
		Error   string
	}{
		CommonData: assets.Common(),
		Regexp:     h.pattern.String(),
		Reviews:    append([]Review(nil), h.reviews...), // copy while locked
		Error:      errMsg,
	}
	h.mu.RUnlock()

	w.WriteHeader(status)
	if err := assets.ExecuteTemplate(w, "validate.html", data); err != nil {
		logger.Log.Error(err, "[validate] executing template")
	}
}

// --- Webhook ---

// admit decodes an AdmissionReview, decides, and sends the review back with
// a Response filled in. Errors are answered with "denied" and a message;
// the webhook must always reply with a valid AdmissionReview.
func (h *Handler) admit(w http.ResponseWriter, r *http.Request) {
	review := &admission.AdmissionReview{}
	if err := json.NewDecoder(r.Body).Decode(review); err != nil || review.Request == nil {
		logger.Log.Error(err, "[validate] cannot decode AdmissionReview")
		writeReview(w, deny("", "cannot decode AdmissionReview"))
		return
	}
	req := review.Request

	pod := &corev1.Pod{}
	if err := json.Unmarshal(req.Object.Raw, pod); err != nil {
		logger.Log.Error(err, "[validate] cannot decode pod")
		writeReview(w, deny(string(req.UID), "cannot decode pod"))
		return
	}

	h.mu.RLock()
	pattern := h.pattern
	h.mu.RUnlock()

	response := &admission.AdmissionResponse{UID: req.UID, Allowed: true}
	for _, c := range pod.Spec.Containers {
		if !pattern.MatchString(c.Image) {
			response = deny(string(req.UID),
				fmt.Sprintf("image %q does not match %q", c.Image, pattern.String()))
			break
		}
	}

	name := req.Name
	if name == "" {
		name = pod.GenerateName // pods created by a Deployment have no name yet
	}
	h.remember(Review{UID: string(req.UID), Namespace: req.Namespace, Name: name, Allowed: response.Allowed})
	logger.Log.Info("[validate] admission decision", "pod", name, "namespace", req.Namespace, "allowed", response.Allowed)

	writeReview(w, response)
}

// remember stores a decision for the UI, keeping only the newest maxReviews.
func (h *Handler) remember(rv Review) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reviews = append([]Review{rv}, h.reviews...)
	if len(h.reviews) > maxReviews {
		h.reviews = h.reviews[:maxReviews]
	}
}

func deny(uid, message string) *admission.AdmissionResponse {
	return &admission.AdmissionResponse{
		UID:     types.UID(uid),
		Allowed: false,
		Result:  &metav1.Status{Message: message},
	}
}

func writeReview(w http.ResponseWriter, response *admission.AdmissionResponse) {
	out := admission.AdmissionReview{
		TypeMeta: metav1.TypeMeta{Kind: "AdmissionReview", APIVersion: "admission.k8s.io/v1"},
		Response: response,
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(out); err != nil {
		logger.Log.Error(err, "[validate] writing response")
	}
}

// Ensure Handler implements handler.Handler.
var _ handler.Handler = (*Handler)(nil)
