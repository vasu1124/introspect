// Package websocket connects the UselessMachine operator to the browser.
package websocket

import (
	"context"
	"encoding/json"
	"time"

	"github.com/olahol/melody"
	"github.com/vasu1124/introspect/pkg/logger"
	uselessmachinev1alpha1 "github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// apiTimeout bounds every Kubernetes API call made for a browser message.
const apiTimeout = 5 * time.Second

var uiMessage = "State updated by UI"

// Notifier pushes UselessMachine updates to all connected browsers.
type Notifier struct {
	websocket *melody.Melody
	client    client.Client
}

// NewNotifier wires up the WebSocket callbacks:
//   - on connect: send the current list of machines
//   - on message: the browser flipped a switch, update that machine's status
func NewNotifier(m *melody.Melody, c client.Client) *Notifier {
	m.HandleConnect(func(s *melody.Session) {
		ctx, cancel := context.WithTimeout(s.Request.Context(), apiTimeout)
		defer cancel()

		ul := &uselessmachinev1alpha1.UselessMachineList{}
		if err := c.List(ctx, ul); err != nil {
			logger.Log.Error(err, "[operatorws] can't list uselessmachines")
			return
		}
		bb, err := json.Marshal(ul)
		if err != nil {
			logger.Log.Error(err, "[operatorws] can't marshal uselessmachinelist")
			return
		}
		if err := s.Write(bb); err != nil {
			logger.Log.Error(err, "[operatorws] can't send updates to websocket")
		}
	})

	m.HandleMessage(func(s *melody.Session, msg []byte) {
		message := &Message{}
		if err := json.Unmarshal(msg, message); err != nil {
			logger.Log.Error(err, "[operatorws] can't unmarshal message")
			return
		}

		ctx, cancel := context.WithTimeout(s.Request.Context(), apiTimeout)
		defer cancel()

		useless := &uselessmachinev1alpha1.UselessMachine{}
		key := client.ObjectKey{Name: message.Name, Namespace: message.Namespace}
		if err := c.Get(ctx, key, useless); err != nil {
			logger.Log.Error(err, "[operatorws] can't get uselessmachine")
			return
		}

		alreadySet := useless.Status.ActualState != nil && *useless.Status.ActualState == message.State &&
			useless.Status.Message != nil && *useless.Status.Message == uiMessage
		if alreadySet {
			return
		}

		useless.Status.ActualState = &message.State
		useless.Status.Message = &uiMessage
		if err := c.Status().Update(ctx, useless); err != nil {
			logger.Log.Error(err, "[operatorws] can't update uselessmachine")
		}
	})

	return &Notifier{m, c}
}

// BroadcastUpdates sends the list of machines to every connected browser.
func (n *Notifier) BroadcastUpdates(ul *uselessmachinev1alpha1.UselessMachineList) error {
	b, err := json.Marshal(ul)
	if err != nil {
		return err
	}
	return n.websocket.Broadcast(b)
}
