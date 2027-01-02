// Package operator runs a tiny Kubernetes operator (controller-runtime) for
// the UselessMachine custom resource. Flip the switch in the UI, and the
// operator flips it back.
//
// The UI walks through what every operator needs, one step at a time:
//
//  1. a CustomResourceDefinition (CRD): teaches Kubernetes a new kind (apply.go)
//  2. an operator: a program that looks after objects of that kind (controller.go)
//  3. custom resources (CRs): the objects themselves (apply.go)
//
// Nothing is installed or started automatically. The page shows the live state
// of the cluster (watch.go), which the browser receives over a WebSocket (state.go).
package operator

import (
	"context"
	_ "embed" // for the go:embed lines below
	"net/http"
	"sync"

	"github.com/olahol/melody"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	controllerRuntime "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// The YAML the editors start with. "go:embed" copies the files into the binary
// at compile time, so the CRD always matches the Go types it was generated from.
var (
	//go:embed useless/config/crd/bases/introspect.actvirtual.com_uselessmachines.yaml
	crdTemplate string
	//go:embed useless/config/samples/introspect_v1alpha1_uselessmachine-1.yaml
	machineTemplate string
)

// scheme tells the client which Go types map to which Kubernetes kinds.
var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(apiextensionsv1.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))
}

// Handler implements handler.Handler for the operator endpoint.
type Handler struct {
	melody     *melody.Melody
	client     client.WithWatch        // nil when there is no cluster
	newManager func() (manager, error) // builds the operator; tests replace it

	mu           sync.Mutex // protects the fields below
	state        State
	stopOperator context.CancelFunc // stops the running operator
}

// New creates a new operator handler. The operator itself is not started.
func New() *Handler {
	controllerRuntime.SetLogger(logger.Log)

	restConfig, err := controllerRuntime.GetConfig()
	if err != nil {
		logger.Log.Info("[operator] disabled, no cluster", "reason", err.Error())
		return newHandler(nil, nil)
	}
	c, err := client.NewWithWatch(restConfig, client.Options{Scheme: scheme})
	if err != nil {
		logger.Log.Error(err, "[operator] disabled, unable to create client")
		return newHandler(nil, nil)
	}
	return newHandler(c, func() (manager, error) { return newManager(restConfig) })
}

func newHandler(c client.WithWatch, newManager func() (manager, error)) *Handler {
	h := &Handler{
		melody:       melody.New(),
		client:       c,
		newManager:   newManager,
		state:        newState(c != nil),
		stopOperator: func() {}, // nothing to stop yet
	}
	h.melody.HandleConnect(h.sendState)
	h.melody.HandleMessage(h.flipSwitch)
	return h
}

// Name implements handler.Handler.
func (h *Handler) Name() string {
	return "operator"
}

// RegisterRoutes implements handler.Handler.
func (h *Handler) RegisterRoutes(mux *http.ServeMux, ctx context.Context) {
	mux.HandleFunc("GET /operator", h.ServeHTTP)
	mux.HandleFunc("GET /operatorws", func(w http.ResponseWriter, r *http.Request) {
		_ = h.melody.HandleRequest(w, r)
	})

	// PUT and DELETE, not POST: a browser never sends these to us from a page
	// of another website without asking first, so no other site can use them.
	mux.HandleFunc("PUT /operator/crd", h.needsCluster(h.applyCRD))
	mux.HandleFunc("DELETE /operator/crd", h.needsCluster(h.deleteCRD))
	mux.HandleFunc("PUT /operator/machines", h.needsCluster(h.applyMachine))
	mux.HandleFunc("DELETE /operator/machines/{namespace}/{name}", h.needsCluster(h.deleteMachine))
	mux.HandleFunc("PUT /operator/controller", h.needsCluster(func(w http.ResponseWriter, r *http.Request) {
		// ctx, not r.Context(): the operator keeps running after this request.
		h.activate(ctx, w)
	}))
	mux.HandleFunc("DELETE /operator/controller", h.needsCluster(h.deactivate))
	logger.Log.Info("[operator] registered /operator and /operatorws")

	if h.client != nil {
		h.watchCluster(ctx)
	}
}

// ServeHTTP handles the operator UI request.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data := struct {
		assets.CommonData
		CRDTemplate     string
		MachineTemplate string
	}{assets.Common(), crdTemplate, machineTemplate}
	if err := assets.ExecuteTemplate(w, "operator.html", data); err != nil {
		logger.Log.Error(err, "[operator] executing template")
	}
}

// Close implements handler.Closer.
func (h *Handler) Close() error {
	return h.melody.Close()
}

// Ensure Handler implements handler.Handler and handler.Closer.
var (
	_ handler.Handler = (*Handler)(nil)
	_ handler.Closer  = (*Handler)(nil)
)
