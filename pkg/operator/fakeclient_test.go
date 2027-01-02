package operator

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"

	"github.com/vasu1124/introspect/pkg/operator/useless/api/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// fakeClient is a tiny cluster in memory. It knows only CRDs and
// UselessMachines, and only the calls that the tests need: any other call
// panics, because the embedded interface is nil.
//
// Why not controller-runtime/pkg/client/fake? In v0.25 it does not compile with
// Kubernetes v0.38. Once a newer controller-runtime does, it can replace this file.
type fakeClient struct {
	client.WithWatch

	mu       sync.Mutex // protects the fields below
	version  int        // goes up with every change, like the resourceVersion in etcd
	crds     map[client.ObjectKey]apiextensionsv1.CustomResourceDefinition
	machines map[client.ObjectKey]v1alpha1.UselessMachine
	watchers []*watch.RaceFreeFakeWatcher
}

func newFakeClient(crds ...*apiextensionsv1.CustomResourceDefinition) *fakeClient {
	c := &fakeClient{
		version:  1,
		crds:     map[client.ObjectKey]apiextensionsv1.CustomResourceDefinition{},
		machines: map[client.ObjectKey]v1alpha1.UselessMachine{},
	}
	for _, crd := range crds {
		c.crds[client.ObjectKeyFromObject(crd)] = *crd
	}
	return c
}

// changedLocked wakes up all watchers. One event each is enough: the handler
// then lists everything again and starts a new watch.
func (c *fakeClient) changedLocked() {
	c.version++
	for _, w := range c.watchers {
		w.Modify(&v1alpha1.UselessMachine{})
	}
	c.watchers = nil
}

func (c *fakeClient) Get(_ context.Context, key client.ObjectKey, obj client.Object, _ ...client.GetOption) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch obj := obj.(type) {
	case *apiextensionsv1.CustomResourceDefinition:
		if crd, ok := c.crds[key]; ok {
			crd.DeepCopyInto(obj)
			return nil
		}
	case *v1alpha1.UselessMachine:
		if machine, ok := c.machines[key]; ok {
			machine.DeepCopyInto(obj)
			return nil
		}
	default:
		return fmt.Errorf("fakeClient does not know %T", obj)
	}
	return notFound(key)
}

func (c *fakeClient) List(_ context.Context, list client.ObjectList, _ ...client.ListOption) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch list := list.(type) {
	case *apiextensionsv1.CustomResourceDefinitionList:
		for _, crd := range c.crds {
			list.Items = append(list.Items, *crd.DeepCopy())
		}
	case *v1alpha1.UselessMachineList:
		for _, machine := range c.machines {
			list.Items = append(list.Items, *machine.DeepCopy())
		}
	default:
		return fmt.Errorf("fakeClient does not know %T", list)
	}
	list.SetResourceVersion(strconv.Itoa(c.version))
	return nil
}

func (c *fakeClient) Watch(_ context.Context, _ client.ObjectList, opts ...client.ListOption) (watch.Interface, error) {
	options := (&client.ListOptions{}).ApplyOptions(opts)
	since, err := strconv.Atoi(options.Raw.ResourceVersion)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	w := watch.NewRaceFreeFake()
	if c.version > since {
		w.Modify(&v1alpha1.UselessMachine{}) // something changed since the list
	} else {
		c.watchers = append(c.watchers, w)
	}
	return w, nil
}

// Apply creates or changes an object. As in Kubernetes, the status stays as it is.
func (c *fakeClient) Apply(_ context.Context, config runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	var head struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	switch head.Kind {
	case "CustomResourceDefinition":
		var crd apiextensionsv1.CustomResourceDefinition
		if err := json.Unmarshal(data, &crd); err != nil {
			return err
		}
		key := client.ObjectKeyFromObject(&crd)
		crd.Status = c.crds[key].Status
		c.crds[key] = crd
	case "UselessMachine":
		var machine v1alpha1.UselessMachine
		if err := json.Unmarshal(data, &machine); err != nil {
			return err
		}
		key := client.ObjectKeyFromObject(&machine)
		machine.Status = c.machines[key].Status
		c.machines[key] = machine
	default:
		return fmt.Errorf("fakeClient does not know kind %q", head.Kind)
	}
	c.changedLocked()
	return nil
}

func (c *fakeClient) Delete(_ context.Context, obj client.Object, _ ...client.DeleteOption) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := client.ObjectKeyFromObject(obj)
	switch obj.(type) {
	case *apiextensionsv1.CustomResourceDefinition:
		if _, ok := c.crds[key]; !ok {
			return notFound(key)
		}
		delete(c.crds, key)
		clear(c.machines) // without the CRD, its objects are gone, too
	case *v1alpha1.UselessMachine:
		if _, ok := c.machines[key]; !ok {
			return notFound(key)
		}
		delete(c.machines, key)
	default:
		return fmt.Errorf("fakeClient does not know %T", obj)
	}
	c.changedLocked()
	return nil
}

func notFound(key client.ObjectKey) error {
	return apierrors.NewNotFound(schema.GroupResource{}, key.String())
}
