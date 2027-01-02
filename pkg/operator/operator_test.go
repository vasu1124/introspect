package operator

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestMain(m *testing.M) {
	assets.TemplateDir = "../../tmpl"
	os.Exit(m.Run())
}

// fakeManager is an operator that does nothing until it is stopped.
type fakeManager struct{ elected chan struct{} }

func (m *fakeManager) Elected() <-chan struct{} { return m.elected }
func (m *fakeManager) Start(ctx context.Context) error {
	close(m.elected)
	<-ctx.Done()
	return nil
}

func establishedCRD() *apiextensionsv1.CustomResourceDefinition {
	return &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: crdName},
		Status: apiextensionsv1.CustomResourceDefinitionStatus{
			Conditions: []apiextensionsv1.CustomResourceDefinitionCondition{
				{Type: apiextensionsv1.Established, Status: apiextensionsv1.ConditionTrue},
			},
		},
	}
}

// start runs a handler against a fake cluster that contains the given objects.
func start(t *testing.T, objects ...client.Object) (*Handler, *http.ServeMux) {
	t.Helper()
	t.Setenv("NAMESPACE", "test")
	byName := func(o client.Object) []string { return []string{o.GetName()} }
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
		WithStatusSubresource(&v1alpha1.UselessMachine{}).
		WithIndex(&apiextensionsv1.CustomResourceDefinition{}, "metadata.name", byName).
		Build()
	h := newHandler(c, func() (manager, error) {
		return &fakeManager{elected: make(chan struct{})}, nil
	})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux, t.Context())
	return h, mux
}

func send(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

func expectStatus(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("expected status %d, got %d: %s", want, w.Code, w.Body)
	}
}

// waitFor waits until the state is as expected; the watches run in the background.
func waitFor(t *testing.T, h *Handler, what string, ok func(State) bool) {
	t.Helper()
	for range 500 {
		h.mu.Lock()
		state := h.state
		h.mu.Unlock()
		if ok(state) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", what)
}

func crdIs(want string) func(State) bool { return func(s State) bool { return s.CRD == want } }
func operatorIs(want string) func(State) bool {
	return func(s State) bool { return s.Operator == want }
}

func TestPageContainsTemplates(t *testing.T) {
	_, mux := start(t)
	w := send(mux, "GET", "/operator", "")
	expectStatus(t, w, http.StatusOK)
	for _, want := range []string{"kind: CustomResourceDefinition", "name: uselessmachine-1"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("page does not contain %q", want)
		}
	}
}

func TestWithoutCluster(t *testing.T) {
	h := newHandler(nil, nil)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux, t.Context())
	expectStatus(t, send(mux, "GET", "/operator", ""), http.StatusOK)
	expectStatus(t, send(mux, "PUT", "/operator/crd", crdTemplate), http.StatusServiceUnavailable)
	expectStatus(t, send(mux, "PUT", "/operator/controller", ""), http.StatusServiceUnavailable)
}

func TestCreateAndDeleteCRD(t *testing.T) {
	h, mux := start(t)
	// Starting introspect must not install the CRD.
	err := h.client.Get(t.Context(), client.ObjectKey{Name: crdName}, &apiextensionsv1.CustomResourceDefinition{})
	if !apierrors.IsNotFound(err) {
		t.Fatalf("expected no CRD at the start, got %v", err)
	}

	expectStatus(t, send(mux, "PUT", "/operator/crd", crdTemplate), http.StatusNoContent)
	waitFor(t, h, "CRD created", crdIs(crdCreating)) // nothing establishes it in a fake cluster
	expectStatus(t, send(mux, "DELETE", "/operator/crd", ""), http.StatusNoContent)
	waitFor(t, h, "CRD deleted", crdIs(crdMissing))
}

func TestEditorsRejectOtherObjects(t *testing.T) {
	h, mux := start(t, establishedCRD())
	waitFor(t, h, "CRD ready", crdIs(crdReady))

	pod := "apiVersion: v1\nkind: Pod\nmetadata:\n  name: evil\n"
	tests := map[string]struct{ path, body string }{
		"pod as CRD":      {"/operator/crd", pod},
		"other CRD":       {"/operator/crd", strings.ReplaceAll(crdTemplate, crdName, "others.example.com")},
		"pod as machine":  {"/operator/machines", pod},
		"broken YAML":     {"/operator/machines", "a: b: c"},
		"empty":           {"/operator/machines", ""},
		"several objects": {"/operator/machines", machineTemplate + "\n---\n" + pod},
		"too large":       {"/operator/machines", machineTemplate + strings.Repeat("#", maxYAMLBytes)},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			expectStatus(t, send(mux, "PUT", tt.path, tt.body), http.StatusBadRequest)
		})
	}
}

func TestMachineNeedsCRD(t *testing.T) {
	_, mux := start(t)
	expectStatus(t, send(mux, "PUT", "/operator/machines", machineTemplate), http.StatusConflict)
}

func TestCreateChangeAndDeleteMachine(t *testing.T) {
	h, mux := start(t, establishedCRD())
	waitFor(t, h, "CRD ready", crdIs(crdReady))

	expectStatus(t, send(mux, "PUT", "/operator/machines", machineTemplate), http.StatusNoContent)
	waitFor(t, h, "machine created in our namespace", func(s State) bool {
		return len(s.Machines) == 1 && s.Machines[0].Namespace == "test" && s.Machines[0].Spec.DesiredState == "On"
	})

	changed := strings.Replace(machineTemplate, `desiredState: "On"`, `desiredState: "Off"`, 1)
	expectStatus(t, send(mux, "PUT", "/operator/machines", changed), http.StatusNoContent)
	waitFor(t, h, "machine changed", func(s State) bool {
		return len(s.Machines) == 1 && s.Machines[0].Spec.DesiredState == "Off"
	})

	expectStatus(t, send(mux, "DELETE", "/operator/machines/test/uselessmachine-1", ""), http.StatusNoContent)
	waitFor(t, h, "machine deleted", func(s State) bool { return len(s.Machines) == 0 })
}

func TestActivateNeedsCRD(t *testing.T) {
	_, mux := start(t)
	expectStatus(t, send(mux, "PUT", "/operator/controller", ""), http.StatusConflict)
}

func TestActivateAndDeactivateTwice(t *testing.T) {
	h, mux := start(t, establishedCRD())
	waitFor(t, h, "CRD ready", crdIs(crdReady))
	waitFor(t, h, "operator is off at the start", operatorIs(operatorOff))
	for range 2 {
		expectStatus(t, send(mux, "PUT", "/operator/controller", ""), http.StatusNoContent)
		waitFor(t, h, "operator on", operatorIs(operatorOn))
		expectStatus(t, send(mux, "DELETE", "/operator/controller", ""), http.StatusNoContent)
		waitFor(t, h, "operator off", operatorIs(operatorOff))
	}
}

func TestDeletingCRDStopsOperator(t *testing.T) {
	h, mux := start(t, establishedCRD())
	waitFor(t, h, "CRD ready", crdIs(crdReady))
	expectStatus(t, send(mux, "PUT", "/operator/controller", ""), http.StatusNoContent)
	waitFor(t, h, "operator on", operatorIs(operatorOn))

	expectStatus(t, send(mux, "DELETE", "/operator/crd", ""), http.StatusNoContent)
	waitFor(t, h, "operator off", operatorIs(operatorOff))
}
