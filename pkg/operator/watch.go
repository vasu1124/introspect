package operator

import (
	"context"
	"errors"
	"time"

	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/watch"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// crdName is the one CRD this demo is about: <plural>.<group>.
const crdName = "uselessmachines.introspect.actvirtual.com"

// onlyOurCRD selects that CRD. We have no permission to see any others.
var onlyOurCRD = client.MatchingFields{"metadata.name": crdName}

// retryInterval is the pause after a failed list or watch.
const retryInterval = time.Second

// watchCluster keeps the state up to date until ctx is cancelled. It does not
// need the operator: the page also shows the machines while nobody looks after them.
func (h *Handler) watchCluster(ctx context.Context) {
	go h.follow(ctx, h.listCRD, onlyOurCRD)
	go h.follow(ctx, h.listMachines)
}

// follow calls list, waits until something changes, and starts over. This is
// what "kubectl get --watch" does, too.
func (h *Handler) follow(ctx context.Context, list func(context.Context) (client.ObjectList, error), opts ...client.ListOption) {
	for ctx.Err() == nil {
		objects, err := list(ctx)
		if err == nil {
			err = h.waitForChange(ctx, objects, opts...)
		}
		if err == nil {
			continue
		}
		select {
		case <-time.After(retryInterval):
		case <-ctx.Done():
		}
	}
}

// waitForChange returns nil as soon as an object differs from the given list.
func (h *Handler) waitForChange(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	// Start at the version of the list, so no change in between is missed.
	since := &client.ListOptions{Raw: &metav1.ListOptions{ResourceVersion: list.GetResourceVersion()}}
	w, err := h.client.Watch(ctx, list, append([]client.ListOption{since}, opts...)...)
	if err != nil {
		return err
	}
	defer w.Stop()

	select {
	case event, ok := <-w.ResultChan():
		if !ok {
			return errors.New("watch closed by the server") // normal after some minutes
		}
		if event.Type == watch.Error {
			return apierrors.FromObject(event.Object)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// listCRD updates the state of the CRD.
func (h *Handler) listCRD(ctx context.Context) (client.ObjectList, error) {
	list := &apiextensionsv1.CustomResourceDefinitionList{}
	err := h.client.List(ctx, list, onlyOurCRD)
	if ctx.Err() != nil {
		return nil, ctx.Err() // shutting down
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		if h.state.CRDError != err.Error() { // log it once, not every second
			logger.Log.Error(err, "[operator] can't list CRDs")
		}
		h.state.CRDError = err.Error()
		h.broadcast()
		return nil, err
	}

	h.state.CRDError = ""
	h.state.CRD = crdState(list.Items)
	if h.state.CRD != crdReady {
		// Without its CRD, an operator can only report errors.
		h.stopLocked()
	}
	h.broadcast()
	return list, nil
}

func crdState(crds []apiextensionsv1.CustomResourceDefinition) string {
	if len(crds) == 0 {
		return crdMissing
	}
	if crds[0].DeletionTimestamp != nil {
		return crdDeleting
	}
	for _, c := range crds[0].Status.Conditions {
		if c.Type == apiextensionsv1.Established && c.Status == apiextensionsv1.ConditionTrue {
			return crdReady
		}
	}
	return crdCreating
}

// listMachines updates the list of machines.
func (h *Handler) listMachines(ctx context.Context) (client.ObjectList, error) {
	list := &v1alpha1.UselessMachineList{}
	err := h.client.List(ctx, list)
	if ctx.Err() != nil {
		return nil, ctx.Err() // shutting down
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if isKindUnknown(err) {
		// No CRD, so there are no machines. That is not a problem.
		changed := len(h.state.Machines) > 0 || h.state.MachinesError != ""
		h.state.Machines = []v1alpha1.UselessMachine{}
		h.state.MachinesError = ""
		if changed {
			h.broadcast()
		}
		return nil, err
	}
	if err != nil {
		if h.state.MachinesError != err.Error() { // log it once, not every second
			logger.Log.Error(err, "[operator] can't list uselessmachines")
		}
		h.state.MachinesError = err.Error()
		h.broadcast()
		return nil, err
	}

	h.state.MachinesError = ""
	h.state.Machines = list.Items
	if h.state.Machines == nil {
		h.state.Machines = []v1alpha1.UselessMachine{} // [] in JSON, not null
	}
	h.broadcast()
	return list, nil
}

// isKindUnknown tells whether err means that the CRD is not installed.
func isKindUnknown(err error) bool {
	return meta.IsNoMatchError(err) || apierrors.IsNotFound(err)
}
