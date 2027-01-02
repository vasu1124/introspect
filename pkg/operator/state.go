package operator

import (
	"context"
	"encoding/json"
	"time"

	"github.com/olahol/melody"
	"github.com/vasu1124/introspect/pkg/logger"
	"github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// apiTimeout bounds every Kubernetes API call made for a browser.
const apiTimeout = 10 * time.Second

// Values of State.CRD.
const (
	crdMissing  = "missing"
	crdCreating = "creating" // accepted, but Kubernetes does not serve it yet
	crdReady    = "ready"
	crdDeleting = "deleting" // Kubernetes first deletes all objects of this kind
)

// Values of State.Operator.
const (
	operatorOff      = "off"
	operatorStarting = "starting" // waits until it is the leader
	operatorOn       = "on"
	operatorStopping = "stopping"
)

// State is everything the page shows. The browser gets a complete new copy
// after every change; it finds out by itself what is different.
type State struct {
	Connected bool                      `json:"connected"` // false: no cluster configured
	CRD       string                    `json:"crd"`
	Operator  string                    `json:"operator"`
	Machines  []v1alpha1.UselessMachine `json:"machines"`

	// What went wrong last, empty if all is well.
	CRDError      string `json:"crdError"`
	OperatorError string `json:"operatorError"`
	MachinesError string `json:"machinesError"`
}

func newState(connected bool) State {
	return State{
		Connected: connected,
		CRD:       crdMissing,
		Operator:  operatorOff,
		Machines:  []v1alpha1.UselessMachine{},
	}
}

// update changes the state and sends it to all browsers. It holds the lock
// until the message is queued, so browsers get the states in the right order.
func (h *Handler) update(change func(*State)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	change(&h.state)
	h.broadcast()
}

// broadcast sends the state to all browsers. The caller must hold h.mu.
func (h *Handler) broadcast() {
	b, err := json.Marshal(h.state)
	if err != nil {
		logger.Log.Error(err, "[operator] can't marshal state")
		return
	}
	_ = h.melody.Broadcast(b) // only queues the message; fails only after Close
}

// sendState sends the current state to a browser that has just connected.
func (h *Handler) sendState(s *melody.Session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if b, err := json.Marshal(h.state); err == nil {
		_ = s.Write(b)
	}
}

// uiMessage is the status message of a machine whose switch was flipped by hand.
var uiMessage = "State updated by UI"

// flipSwitch handles a message from the browser: somebody flipped a switch.
// It changes the *actual* state only. The desired state stays as it is, and
// if the operator is active, it notices the difference and flips it back.
func (h *Handler) flipSwitch(s *melody.Session, msg []byte) {
	if h.client == nil {
		return
	}
	var flip struct {
		Name      string                       `json:"name"`
		Namespace string                       `json:"namespace"`
		State     v1alpha1.UselessMachineState `json:"state"`
	}
	if err := json.Unmarshal(msg, &flip); err != nil {
		logger.Log.Error(err, "[operatorws] can't unmarshal message")
		return
	}

	ctx, cancel := context.WithTimeout(s.Request.Context(), apiTimeout)
	defer cancel()

	machine := &v1alpha1.UselessMachine{}
	key := client.ObjectKey{Name: flip.Name, Namespace: flip.Namespace}
	if err := h.client.Get(ctx, key, machine); err != nil {
		logger.Log.Error(err, "[operatorws] can't get uselessmachine")
		return
	}
	machine.Status.ActualState = &flip.State
	machine.Status.Message = &uiMessage
	if err := h.client.Status().Update(ctx, machine); err != nil {
		logger.Log.Error(err, "[operatorws] can't update uselessmachine")
	}
}
