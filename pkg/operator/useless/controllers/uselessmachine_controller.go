// SPDX-FileCopyrightText: 2018 vasu1124
//
// SPDX-License-Identifier: Apache-2.0

package controllers

import (
	"context"
	"reflect"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	introspectv1alpha1 "github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
)

// UselessMachineReconciler reconciles a UselessMachine object
type UselessMachineReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=introspect.actvirtual.com,resources=uselessmachines,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=introspect.actvirtual.com,resources=uselessmachines/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=introspect.actvirtual.com,resources=uselessmachines/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
func (r *UselessMachineReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	// Fetch the Useless instance
	instance := &introspectv1alpha1.UselessMachine{}
	if err := r.Get(ctx, req.NamespacedName, instance); err != nil {
		log.Info("[controller] unable to fetch UselessMachine")
		// we'll ignore not-found errors, since they can't be fixed by an immediate
		// requeue (we'll need to wait for a new notification), and we can get them
		// on deleted requests.
		// Object not found, return. Created objects are automatically garbage collected.
		// For additional cleanup logic use finalizers.
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	desiredStatus := *r.desiredStatus(instance)
	if !reflect.DeepEqual(instance.Status, desiredStatus) {
		go func() {
			log.Info("[controller] Updating UselessMachine", "Status", instance.Status.ActualState, "DesiredStatus", desiredStatus.ActualState)
			// We pretend that the update take 4sec, otherwise demonstrating is futile
			select {
			case <-time.After(4 * time.Second):
			case <-ctx.Done():
				return // the operator was stopped
			}
			instance.Status = desiredStatus
			if err := r.Status().Update(ctx, instance); err != nil {
				log.Info("[controller] Unable to update UselessMachine status")
			}
		}()
		return ctrl.Result{}, nil
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *UselessMachineReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&introspectv1alpha1.UselessMachine{}).
		Named("uselessmachine").
		Complete(r)
}

func (r *UselessMachineReconciler) desiredStatus(u *introspectv1alpha1.UselessMachine) *introspectv1alpha1.UselessMachineStatus {
	message := "State updated by introspect"
	desiredState := u.Spec.DesiredState
	return &introspectv1alpha1.UselessMachineStatus{
		Message:     &message,
		ActualState: &desiredState,
	}
}
