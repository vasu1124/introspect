// Package kube holds the two small Kubernetes helpers that several demos
// share: finding out which namespace we run in, and building a clientset.
package kube

import (
	"fmt"
	"os"
	"strings"

	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
)

// serviceAccountNamespaceFile is mounted into every pod by Kubernetes.
const serviceAccountNamespaceFile = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"

// Namespace returns the namespace this process runs in.
// Order: $NAMESPACE env var, then the service account file, then "default".
func Namespace() string {
	if ns := os.Getenv("NAMESPACE"); ns != "" {
		return ns
	}
	if b, err := os.ReadFile(serviceAccountNamespaceFile); err == nil {
		if ns := strings.TrimSpace(string(b)); ns != "" {
			return ns
		}
	}
	return "default"
}

// Clientset connects to the cluster. It uses the in-cluster service account
// when running in a pod, or your ~/.kube/config when running locally.
// It returns an error (instead of exiting) when no cluster is reachable, so
// the demos that need Kubernetes can simply switch themselves off.
func Clientset() (kubernetes.Interface, error) {
	rc, err := config.GetConfig()
	if err != nil {
		return nil, fmt.Errorf("no kubeconfig: %w", err)
	}
	cs, err := kubernetes.NewForConfig(rc)
	if err != nil {
		return nil, fmt.Errorf("creating clientset: %w", err)
	}
	return cs, nil
}
