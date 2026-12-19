# SPDX-FileCopyrightText: 2018 vasu1124
#
# SPDX-License-Identifier: GPL-3.0-or-later

# --- build stage: compile a static Go binary ---------------------------------
# Build on the native platform and let Go cross-compile: emulating arm64 is slow.
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

WORKDIR /introspect
# Download dependencies first, so this layer is cached when only code changes.
COPY go.* ./
RUN go mod download

# Set by Docker to the platform the image is built for.
ARG TARGETOS
ARG TARGETARCH
# Compile the big dependencies in their own layer too: they take minutes, our own
# code takes seconds. The list only affects speed, a missing package does no harm.
ENV CGO_ENABLED=0
RUN GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    k8s.io/client-go/kubernetes \
    k8s.io/client-go/plugin/pkg/client/auth \
    sigs.k8s.io/controller-runtime \
    go.etcd.io/etcd/client/v3 \
    github.com/redis/go-redis/v9 \
    github.com/spf13/viper \
    github.com/prometheus/client_golang/prometheus/promhttp

COPY cmd cmd
COPY pkg pkg

# .git is not copied into the image, so Go cannot embed the commit itself;
# pass it in with -ldflags -X instead. The version number comes from
# pkg/version (bumped by release-please).
# Declared this late because a changed ARG invalidates every RUN layer after it.
ARG gitCommit=dev
ARG gitTreeState=dirty
RUN GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags "-s -w \
      -X github.com/vasu1124/introspect/pkg/version.gitCommit=${gitCommit} \
      -X github.com/vasu1124/introspect/pkg/version.gitTreeState=${gitTreeState} \
      -X github.com/vasu1124/introspect/pkg/version.buildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    -o introspect-linux ./cmd

# --- final stage: small runtime image ---------------------------------------
FROM alpine:3
LABEL maintainer="vasu1124@actvirtual.com" \
    immutable.labels=true \
    org.opencontainers.image.vendor="actvirtual" \
    org.opencontainers.image.licenses="GPL-3.0" \
    org.opencontainers.image.title="Introspect" \
    org.opencontainers.image.source="https://github.com/vasu1124/introspect" \
    org.opencontainers.image.description="DemoSuite for Kubernetes" \
    com.actvirtual.quality="evaluation" \
    com.actvirtual.product="DemoSuite"

# ca-certificates: to talk to TLS endpoints. The binary is static, so
# nothing else is needed.
RUN apk --no-cache add ca-certificates

WORKDIR /introspect
COPY --from=builder /introspect/introspect-linux ./
COPY tmpl tmpl
COPY css css

# Don't run as root inside the container.
USER 65532:65532

EXPOSE 9090 9443
CMD ["./introspect-linux"]
