# etc/ — local demo configuration

These files let you run introspect locally (`go run ./cmd`) with the same
layout a pod sees, where they are mounted from Kubernetes objects:

| Local path              | In the pod                        | Kubernetes object |
|-------------------------|-----------------------------------|-------------------|
| `etc/config/`           | `/etc/config/`                    | ConfigMap         |
| `etc/config/dynconfig/` | `/etc/config/dynconfig/`          | ConfigMap `introspect-dynconfig` |
| `etc/secret/`           | `/etc/secret/`                    | Secret            |
| `etc/tls/`              | `etc/tls/` (HTTPS + webhook)      | Secret `introspect-tls` |

## ⚠️ These are demo credentials, not secrets

`etc/secret/*` and `etc/tls/server.key` are committed **on purpose** so the
demos work out of the box. They are public. Never reuse them anywhere real.

In a real project you would never commit a private key or password. To create
your own TLS key and certificate (signed by your cluster's CA, as the
validating webhook requires), run:

```bash
make tls   # runs hack/kube-sign.sh
```
