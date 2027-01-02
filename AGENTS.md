# AGENTS.md - Introspect Project Agent Guidelines

This document provides context and guidelines for AI agents working on the Introspect project.

> **Introspect is an educational project.** Code must stay readable for Go and
> Kubernetes beginners: prefer the standard library, one obvious way of doing
> things, short functions, and comments that explain *why*.

---

## 📌 Project Overview

**Introspect** is a Go-based Kubernetes web application demonstrating cloud-native patterns:
- Leader election with Kubernetes leases
- Kubernetes operators (controller-runtime)
- Admission webhooks
- Liveness/readiness probes
- Dynamic config reload from a mounted ConfigMap
- Database integrations (etcd, Valkey)
- Mandelbrot fractal HPA load generator
- Prometheus metrics, structured logging

**Tech Stack**: Go 1.27, client-go, controller-runtime v0.25, Cobra, Viper, Zap (via logr), Prometheus client, melody (WebSockets)

---

## 📁 Project Structure

```
introspect/
├── cmd/
│   ├── main.go               # Entry point
│   └── introspect/
│       ├── root.go           # Cobra root command, Viper config binding, logger init
│       ├── server.go         # "server" subcommand (default), signal handling
│       └── version.go        # "version" subcommand
├── pkg/
│   ├── handler/              # Handler + Closer interfaces
│   ├── server/               # HTTP server, middleware, handler registry (handlers.go)
│   ├── assets/               # Template rendering (cached) + static file serving
│   ├── config/               # Central Config struct
│   ├── kube/                 # Shared helpers: Namespace(), Clientset()
│   ├── logger/               # Zap-based logr logger + log subscriptions
│   ├── version/              # Build/version info
│   │
│   ├── environ/              # Environment introspection + custom metrics
│   ├── cookie/               # Cookie demo
│   ├── dynconfig/            # ConfigMap hot-reload (fsnotify) + WebSocket
│   ├── validate/             # Validating admission webhook + UI
│   ├── election/             # Leader election demo
│   ├── guestbook/            # Guestbook: guestbook.go + etcd.go + valkey.go backends
│   ├── mandelbrot/           # Fractal renderer (HPA CPU load)
│   ├── healthz/              # Liveness/readiness probes + live UI (probeconfig.go)
│   ├── operator/             # UselessMachine operator: CRD/CR editors, on/off switch, live view
│   ├── network/              # Network info (read once at startup)
│   └── osinfo/               # OS info (build tags: linux/darwin)
├── tmpl/                     # HTML templates (layout.html + one file per page)
├── css/                      # Static CSS/JS served at /css/ (incl. page scripts)
├── etc/                      # Local demo config/secrets/TLS (see etc/README.md)
├── kubernetes/               # K8s manifests (kustomize, helm, kapp)
├── docker/                   # Dockerfiles used by Tilt / `make docker`
├── hack/                     # Helper scripts (TLS signing, load generation, ...)
├── Tiltfile                  # Tilt dev workflow
├── Makefile                  # Build automation
└── Dockerfile                # Multi-stage release build (used by CI)
```

---

## 🎯 Key Architectural Patterns

### Handler Interface (pkg/handler/handler.go)
Every feature package implements `handler.Handler`:
```go
type Handler interface {
    Name() string
    RegisterRoutes(mux *http.ServeMux, ctx context.Context)
}
type Closer interface { Close() error }  // optional cleanup on shutdown
```
Handlers are listed in `server.BuildHandlers()` (pkg/server/handlers.go) and passed to `server.New(cfg, handlers...)`.

Every feature package follows the same layout: package doc comment (what Kubernetes
concept it demonstrates) → types → `New()` → `Name()` → `RegisterRoutes()` → HTTP handlers → `Close()`.

### Lifecycle and context
- `cmd/introspect/server.go` creates a context with `signal.NotifyContext` (SIGINT/SIGTERM).
- `Server.Run(ctx)` passes that ctx to every `RegisterRoutes`. **Background work
  (watchers, leader election, controller manager) is started in `RegisterRoutes`
  with this ctx**, so it stops automatically on shutdown.
- `Server.Run` returns an error if it cannot listen; the process then exits with code 1.
- `New()` must not start goroutines or wait for a database (that delays startup). It may connect to Kubernetes; if no cluster
  is reachable (`kube.Clientset()` returns an error) the feature disables itself
  instead of crashing.
- Request handlers use `r.Context()`.

### Routing
Use Go 1.22+ method patterns: `mux.HandleFunc("POST /guestbook", ...)`. The mux
then answers wrong methods with 405 by itself. After a form POST, redirect with
`303 See Other` (Post/Redirect/Get).

### Server (pkg/server/)
- Static routes: `GET /{$}` (menu), `/favicon.ico`, `/css/`, `/metrics`
- Middleware chain: Recover → Logging → Metrics
- Metrics are labelled with the route pattern (`r.Pattern`), never the raw path

### Configuration (pkg/config/config.go)
Single `Config` struct with `Default` var, filled by (later wins):
defaults → `.introspect.yaml` → `INTROSPECTENV_*` env vars → CLI flags.
The logger is re-initialized in `rootCmd.PersistentPreRun` after flags are bound.

### Logging (pkg/logger/logger.go)
Use `logger.Log` (logr) everywhere:
`logger.Log.Info("[pkg] msg", "key", val)` / `logger.Log.Error(err, "[pkg] msg", "key", val)`.
`logger.Subscribe(match, fn)` streams matching log entries (used by healthz).

### Templates & Assets (pkg/assets/)
- Pages are in `tmpl/`, each parsed together with `tmpl/layout.html`
- `assets.ExecuteTemplate(w, "page.html", data)` caches parsed templates and
  renders into a buffer (clean 500 on error). With `--development`, templates
  are re-read on every request.
- Page data embeds `assets.CommonData`; fill it with `assets.Common()`.
- Larger page JavaScript lives in `css/<page>.js`, not inline in the template.

### Themes
- Templates are styled with Tailwind classes for the default **dark** theme.
- Other themes are plain CSS files that re-colour those classes while
  `<html data-theme="...">` matches, e.g. `css/theme-sketch.css` (Excalidraw-like:
  white paper, ink outlines, pastel fills, Excalifont + Courier New digits).
- The picker in `tmpl/layout.html` + `css/theme.js` stores the choice in `localStorage`.
- When adding markup, stick to the existing Tailwind colour families
  (gray, red/rose, green/emerald, blue/primary, …) so every theme maps them.
- Bundled fonts live in `css/fonts/`; third-party licences are declared in `.reuse/dep5`.

---

## 🧪 Testing

```bash
make test                 # go fmt, go vet, go test -race ./...
go test -race ./pkg/<feature>/...
go test -bench=. ./pkg/mandelbrot
```

- Every feature package has `httptest`-based tests (stdlib `testing` only).
- Tests that render pages set `assets.TemplateDir = "../../tmpl"` in `TestMain`.
- Tests must not need a cluster: build the `Handler` struct directly or pass fakes
  (`dynconfig.NewWithClient(fake.NewSimpleClientset())`, guestbook `fakeBackend`).
- `pkg/operator/useless/controllers` uses envtest (needs `KUBEBUILDER_ASSETS`;
  CI installs it with `setup-envtest`).

---

## 🛠 Development Workflow

```bash
go run ./cmd --development --log-level=debug   # local, no cluster needed
make kind-up && tilt up                        # full dev loop in Kind
make test                                      # fmt + vet + race tests
make vulncheck                                 # govulncheck
make build                                     # docker build
make manifests / make generate                 # operator CRD/RBAC/deepcopy (controller-gen)
```

---

## 📋 Agent Task Guidelines

### Adding a feature
1. Create `pkg/<feature>/<feature>.go` implementing `handler.Handler` (follow the layout above)
2. Add `tmpl/<feature>.html` (define `title`/`content`, end with `{{template "layout.html" .}}`)
3. Register it in `pkg/server/handlers.go`
4. Add `pkg/<feature>/<feature>_test.go` using `httptest`
5. Run `make test`

### Fixing bugs / refactoring
- Protect shared state with `sync.Mutex`/`RWMutex` or `sync/atomic` types; document what a mutex protects
- Don't hold a lock while doing network I/O
- Bound anything user-controlled (loop counts, list sizes)
- Prefer deleting code to adding abstraction

---

## ⚠️ Known Issues & Technical Debt

| Area | Issue |
|------|-------|
| Config | Guestbook and dynconfig use their own Viper instances (they watch separate files) |
| Operator | "Activate operator" on `/operator` is kept in memory, per replica: it is off after a restart, and other replicas do not know about it |
| Frontend | `css/tailwindcss.js` is the Tailwind Play CDN runtime (~400 KB, compiles CSS in the browser). Prebuilding would need a Tailwind CLI build step |
| Security | Demo credentials and TLS key are committed on purpose (see `etc/README.md`) |
| Observability | No distributed tracing |

---

## 🚀 CI/CD Pipeline (`.github/workflows/`)

| Workflow | Purpose |
|----------|---------|
| `build.yml` | `test` job (vet, `go test -race`, govulncheck) gates the multi-arch image build/push |
| `release.yml` | Release Please + GoReleaser |
| `codeql.yml` | Static analysis |
| `scorecard.yml` | OpenSSF Scorecard |
| `reuse.yml` | REUSE license compliance |

---

## 🤖 Agent Instructions Summary

**DO:**
- ✅ Run `make test` (includes `go test -race ./...`) before completing tasks
- ✅ Follow the `handler.Handler` pattern and package layout
- ✅ Start background work in `RegisterRoutes` with the given ctx
- ✅ Use `logger.Log`, `assets.ExecuteTemplate`, `assets.Common()`, `kube.Namespace()`/`kube.Clientset()`
- ✅ Keep code beginner-friendly

**DON'T:**
- ❌ Create shared mutable state without a mutex/atomic
- ❌ Use `context.Background()` inside request handlers
- ❌ Install the UselessMachine CRD from manifests or code: users create it on `/operator` (the template is embedded from `pkg/operator/useless/config/`)
- ❌ Call `GetConfigOrDie()` or otherwise exit when no cluster is available
- ❌ Add dependencies without `go mod tidy` + `go mod verify`
