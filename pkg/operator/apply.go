package operator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/vasu1124/introspect/pkg/kube"
	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	// maxYAMLBytes limits what the editors can send.
	maxYAMLBytes = 256 * 1024
	// fieldOwner is the name under which Kubernetes records our changes.
	fieldOwner = client.FieldOwner("introspect-ui")
)

// needsCluster answers with an error when there is no cluster.
func (h *Handler) needsCluster(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.client == nil {
			writeError(w, http.StatusServiceUnavailable, errors.New("introspect is not connected to a Kubernetes cluster"))
			return
		}
		next(w, r)
	}
}

// applyCRD creates or changes our CRD, like "kubectl apply".
func (h *Handler) applyCRD(w http.ResponseWriter, r *http.Request) {
	obj, err := readYAML(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// Anybody can open this page, so it must not install arbitrary CRDs.
	crdKind := apiextensionsv1.SchemeGroupVersion.WithKind("CustomResourceDefinition")
	if obj.GroupVersionKind() != crdKind || obj.GetName() != crdName {
		writeError(w, http.StatusBadRequest, fmt.Errorf("this editor only accepts the CustomResourceDefinition named %q", crdName))
		return
	}
	h.apply(w, r, obj)
}

// applyMachine creates or changes a UselessMachine, like "kubectl apply".
func (h *Handler) applyMachine(w http.ResponseWriter, r *http.Request) {
	obj, err := readYAML(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	gvk := obj.GroupVersionKind()
	if gvk.Group != v1alpha1.GroupVersion.Group || gvk.Kind != "UselessMachine" {
		writeError(w, http.StatusBadRequest, errors.New("this editor only accepts objects of kind UselessMachine"))
		return
	}
	if obj.GetNamespace() == "" {
		obj.SetNamespace(kube.Namespace())
	}
	if !h.isCRDReady() {
		writeError(w, http.StatusConflict, errNeedsCRD)
		return
	}
	h.apply(w, r, obj)
}

func (h *Handler) isCRDReady() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state.CRD == crdReady
}

// readYAML reads the one Kubernetes object in the request body.
func readYAML(w http.ResponseWriter, r *http.Request) (*unstructured.Unstructured, error) {
	decoder := yaml.NewYAMLOrJSONDecoder(http.MaxBytesReader(w, r.Body, maxYAMLBytes), 4096)
	obj := &unstructured.Unstructured{}
	if err := decoder.Decode(obj); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if err := decoder.Decode(&unstructured.Unstructured{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("only one object at a time, please")
	}
	return obj, nil
}

// apply sends obj to Kubernetes with "server-side apply", which creates the
// object, or changes it if it exists.
func (h *Handler) apply(w http.ResponseWriter, r *http.Request, obj *unstructured.Unstructured) {
	ctx, cancel := context.WithTimeout(r.Context(), apiTimeout)
	defer cancel()

	// ForceOwnership: also change fields that were last set with kubectl.
	err := h.client.Apply(ctx, client.ApplyConfigurationFromUnstructured(obj), fieldOwner, client.ForceOwnership)
	writeResult(w, "apply", obj, err)
}

// deleteCRD deletes our CRD. Kubernetes then deletes all UselessMachines, too.
func (h *Handler) deleteCRD(w http.ResponseWriter, r *http.Request) {
	h.delete(w, r, &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: crdName},
	})
}

// deleteMachine deletes one UselessMachine.
func (h *Handler) deleteMachine(w http.ResponseWriter, r *http.Request) {
	h.delete(w, r, &v1alpha1.UselessMachine{
		ObjectMeta: metav1.ObjectMeta{Namespace: r.PathValue("namespace"), Name: r.PathValue("name")},
	})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request, obj client.Object) {
	ctx, cancel := context.WithTimeout(r.Context(), apiTimeout)
	defer cancel()

	err := client.IgnoreNotFound(h.client.Delete(ctx, obj)) // already gone is fine
	writeResult(w, "delete", obj, err)
}

// writeResult answers a request that changed obj. There is nothing to say on
// success: the browser sees the change over the WebSocket.
func writeResult(w http.ResponseWriter, action string, obj client.Object, err error) {
	if err != nil {
		logger.Log.Error(err, "[operator] request failed", "action", action, "name", obj.GetName())
		writeError(w, statusCode(err), err)
		return
	}
	logger.Log.Info("[operator] request done", "action", action, "namespace", obj.GetNamespace(), "name", obj.GetName())
	w.WriteHeader(http.StatusNoContent)
}

// statusCode returns the HTTP status with which Kubernetes answered.
func statusCode(err error) int {
	var status apierrors.APIStatus
	if errors.As(err, &status) && status.Status().Code >= 400 {
		return int(status.Status().Code)
	}
	return http.StatusBadGateway // no answer from Kubernetes
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
