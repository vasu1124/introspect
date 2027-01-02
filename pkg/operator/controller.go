package operator

import (
	"context"
	"errors"
	"net/http"

	"github.com/vasu1124/introspect/pkg/kube"
	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/operator/useless/controllers"
	"k8s.io/client-go/rest"
	controllerRuntime "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/config"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

var (
	errNeedsCRD = errors.New("Kubernetes does not know the kind UselessMachine yet: create the CRD first (step 1)")
	errStopping = errors.New("the operator is still stopping, try again in a moment")
)

// manager is the part of controllerRuntime.Manager that we use. A manager runs
// our controller, and everything a controller needs: caches, leader election, ...
type manager interface {
	Start(ctx context.Context) error // blocks until ctx is cancelled
	Elected() <-chan struct{}        // closed when this replica is the leader
}

// newManager builds the operator. A stopped manager cannot be started again,
// so every activation needs a new one.
func newManager(restConfig *rest.Config) (manager, error) {
	yes := true
	mgr, err := controllerRuntime.NewManager(restConfig, controllerRuntime.Options{
		Scheme:                  scheme,
		LeaderElection:          true, // only one replica reconciles at a time
		LeaderElectionNamespace: kube.Namespace(),
		LeaderElectionID:        "useless.introspect.actvirtual.com",
		// Give up the lease when stopping. Otherwise, the next activation
		// waits until the old lease expires.
		LeaderElectionReleaseOnCancel: true,
		// Controller names must be unique per process, for the sake of their
		// metrics. Ours comes back with every activation.
		Controller: config.Controller{SkipNameValidation: &yes},
		// No extra metrics port: introspect has its own /metrics.
		Metrics: metricsserver.Options{BindAddress: "0"},
		Logger:  controllerRuntime.Log.WithName("operator"),
	})
	if err != nil {
		return nil, err
	}
	reconciler := &controllers.UselessMachineReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}
	if err := reconciler.SetupWithManager(mgr); err != nil {
		return nil, err
	}
	return mgr, nil
}

// activate handles "Activate operator". The operator runs until it is
// deactivated, or until ctx is cancelled because the server stops.
//
// It runs in this process only. With several replicas of introspect, each one
// has its own operator, and leader election picks the one that works.
func (h *Handler) activate(ctx context.Context, w http.ResponseWriter) {
	h.mu.Lock()
	defer h.mu.Unlock()

	switch {
	case h.state.Operator == operatorStopping:
		writeError(w, http.StatusConflict, errStopping)
		return
	case h.state.Operator != operatorOff:
		w.WriteHeader(http.StatusNoContent) // already active
		return
	case h.state.CRD != crdReady:
		writeError(w, http.StatusConflict, errNeedsCRD)
		return
	}

	mgr, err := h.newManager()
	if err != nil {
		logger.Log.Error(err, "[operator] unable to create manager")
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	h.stopOperator = cancel
	h.state.Operator = operatorStarting
	h.state.OperatorError = ""
	h.broadcast()
	go h.run(runCtx, mgr)
	w.WriteHeader(http.StatusNoContent)
}

// run runs the operator until ctx is cancelled.
func (h *Handler) run(ctx context.Context, mgr manager) {
	logger.Log.Info("[operator] activated")
	go func() {
		select {
		case <-mgr.Elected():
			h.update(func(s *State) {
				if ctx.Err() == nil && s.Operator == operatorStarting {
					s.Operator = operatorOn
				}
			})
		case <-ctx.Done():
		}
	}()

	err := mgr.Start(ctx)

	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopOperator() // also if Start failed by itself: end the goroutine above
	h.state.Operator = operatorOff
	if err != nil {
		logger.Log.Error(err, "[operator] stopped with an error")
		h.state.OperatorError = err.Error()
	} else {
		logger.Log.Info("[operator] deactivated")
	}
	h.broadcast()
}

// deactivate handles "Deactivate operator".
func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopLocked()
	h.broadcast()
	w.WriteHeader(http.StatusNoContent)
}

// stopLocked tells the operator to stop, if it is running; run reports when
// that is done. The caller must hold h.mu.
func (h *Handler) stopLocked() {
	if h.state.Operator == operatorStarting || h.state.Operator == operatorOn {
		h.state.Operator = operatorStopping
		h.stopOperator()
	}
}
