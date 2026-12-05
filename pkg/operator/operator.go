// Package operator runs a tiny Kubernetes operator (controller-runtime) for
// the UselessMachine custom resource and streams its state to the browser
// over a WebSocket. Flip the switch in the UI, and the operator flips it back.
package operator

import (
	"context"
	"net/http"

	"github.com/olahol/melody"
	"github.com/vasu1124/introspect/pkg/assets"
	"github.com/vasu1124/introspect/pkg/handler"
	"github.com/vasu1124/introspect/pkg/kube"
	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	"github.com/vasu1124/introspect/pkg/operator/useless/controllers"
	"github.com/vasu1124/introspect/pkg/operator/websocket"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	controllerRuntime "sigs.k8s.io/controller-runtime"
)

// scheme tells the client which Go types map to which Kubernetes kinds.
var scheme = runtime.NewScheme()

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(v1alpha1.AddToScheme(scheme))
}

// Handler implements handler.Handler for the operator endpoint.
type Handler struct {
	melody *melody.Melody
	mgr    controllerRuntime.Manager // nil when no cluster is reachable
}

// New creates a new operator handler.
func New() *Handler {
	h := &Handler{melody: melody.New()}

	controllerRuntime.SetLogger(logger.Log)

	restConfig, err := controllerRuntime.GetConfig()
	if err != nil {
		logger.Log.Info("[operator] disabled, no cluster", "reason", err.Error())
		return h
	}

	mgr, err := controllerRuntime.NewManager(restConfig, controllerRuntime.Options{
		Scheme:                  scheme,
		LeaderElection:          true, // only one replica reconciles at a time
		LeaderElectionNamespace: kube.Namespace(),
		LeaderElectionID:        "useless.introspect.actvirtual.com",
		Logger:                  controllerRuntime.Log.WithName("operator"),
	})
	if err != nil {
		logger.Log.Error(err, "[operator] unable to create manager")
		return h
	}

	reconciler := &controllers.UselessMachineReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Notifier: websocket.NewNotifier(h.melody, mgr.GetClient()),
	}
	if err := reconciler.SetupWithManager(mgr); err != nil {
		logger.Log.Error(err, "[operator] unable to create controller")
		return h
	}

	h.mgr = mgr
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
	logger.Log.Info("[operator] registered /operator and /operatorws")

	// Run the controller manager until the server shuts down.
	if h.mgr != nil {
		go func() {
			if err := h.mgr.Start(ctx); err != nil {
				logger.Log.Error(err, "[operator] manager stopped")
			}
		}()
	}
}

// ServeHTTP handles the operator UI request.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data := struct{ assets.CommonData }{assets.Common()}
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
