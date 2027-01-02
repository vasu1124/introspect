// SPDX-FileCopyrightText: 2018 vasu1124
//
// SPDX-License-Identifier: Apache-2.0

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// NOTE: json tags are required.  Any new fields you add must have json tags for the fields to be serialized.

// UselessMachineSpec defines the desired state of a UselessMachine
type UselessMachineSpec struct {
	// Desired state of the machine, can only be On or Off
	// +required
	DesiredState UselessMachineState `json:"desiredState"`
}

// UselessMachineStatus defines the observed state of a UselessMachine
type UselessMachineStatus struct {
	// +optional
	ActualState *UselessMachineState `json:"actualState,omitempty"`
	// +optional
	Message *string `json:"message,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=useless
// +kubebuilder:printcolumn:name="Desired",type="string",JSONPath=".spec.desiredState",description="Desired state"
// +kubebuilder:printcolumn:name="Actual",type="string",JSONPath=".status.actualState",description="Actual state"
// +kubebuilder:printcolumn:name="Message",type="string",JSONPath=".status.message",description="Controller message"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

// UselessMachine is the Schema for the uselessmachines API
type UselessMachine struct {
	metav1.TypeMeta `json:",inline"`

	// metadata is a standard object metadata
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// spec defines the desired state of UselessMachine
	// +required
	Spec UselessMachineSpec `json:"spec"`

	// status defines the observed state of UselessMachine
	// +optional
	Status UselessMachineStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// UselessMachineList contains a list of UselessMachine
type UselessMachineList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []UselessMachine `json:"items"`
}

// UselessMachineState describes the state
// +kubebuilder:validation:Enum=On;Off
type UselessMachineState string

// UselessMachineState Enum
const (
	UselessMachineStateOn  UselessMachineState = "On"
	UselessMachineStateOff UselessMachineState = "Off"
)

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(SchemeGroupVersion, &UselessMachine{}, &UselessMachineList{})
		return nil
	})
}
