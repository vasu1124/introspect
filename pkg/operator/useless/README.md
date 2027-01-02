# useless

The operator of the "Useless Machine" demo. It watches `UselessMachine` objects and
sets their actual state (`status`) back to their desired state (`spec`).

It is used in two ways:

- **Inside introspect:** `pkg/operator` runs the controller and has a UI for it, at
  `/operator`. The YAML editors there start with the CRD and the first sample from
  `config/`, which are compiled into introspect. The permissions of introspect are
  in `kubernetes/introspect/rbac`, not here.
- **On its own:** like any other [kubebuilder](https://book.kubebuilder.io) project,
  with `cmd/main.go` and the manifests in `config/`.

## Layout

The layout is the one of kubebuilder v4, with two differences:

- The controller is in `controllers/`, not in `internal/controller/`: Go does not
  allow `pkg/operator` to import an `internal` package from here.
- There is no `go.mod` here; the one of introspect is used.

## Common tasks

```sh
make help                # list all tasks
make manifests generate  # after changing api/ or a +kubebuilder marker: CRD, RBAC, DeepCopy
make test                # unit tests, with a real API server (envtest)
make lint
make run                 # run the operator on your machine, against the current cluster
```

To run the operator on its own in a cluster. Do not activate the one on `/operator`
at the same time: both would do the same work.

```sh
make docker-build docker-push IMG=<some-registry>/useless:tag
make deploy IMG=<some-registry>/useless:tag   # includes the CRD
kubectl apply -k config/samples/
make undeploy                                 # also deletes the CRD, and so all machines
```

`make test-e2e` creates a Kind cluster of its own, and deletes it afterwards.
