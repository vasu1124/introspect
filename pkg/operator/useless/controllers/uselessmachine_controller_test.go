// SPDX-FileCopyrightText: 2018 vasu1124
//
// SPDX-License-Identifier: Apache-2.0

package controllers

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	introspectv1alpha1 "github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
)

var _ = Describe("UselessMachine Controller", func() {
	Context("When reconciling a resource", func() {
		const (
			resourceName      = "test-resource"
			resourceNamespace = "default"
		)

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: resourceNamespace,
		}
		uselessmachine := &introspectv1alpha1.UselessMachine{}

		BeforeEach(func() {
			By("creating the custom resource for the Kind UselessMachine")
			err := k8sClient.Get(ctx, typeNamespacedName, uselessmachine)
			if err != nil && errors.IsNotFound(err) {
				resource := &introspectv1alpha1.UselessMachine{
					Name:      resourceName,
					Namespace: resourceNamespace,
					Spec: introspectv1alpha1.UselessMachineSpec{
						DesiredState: introspectv1alpha1.UselessMachineStateOn,
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &introspectv1alpha1.UselessMachine{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())

			By("Cleanup the specific resource instance UselessMachine")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})
		It("should successfully reconcile the resource", func() {
			By("Reconciling the created resource")
			controllerReconciler := &UselessMachineReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})
			Expect(err).NotTo(HaveOccurred())

			By("Waiting for the actual state to become the desired state (after about 4 seconds)")
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, typeNamespacedName, uselessmachine)).To(Succeed())
				g.Expect(uselessmachine.Status.ActualState).To(HaveValue(Equal(introspectv1alpha1.UselessMachineStateOn)))
			}, "15s", "200ms").Should(Succeed())
		})
	})
})
