# SPDX-FileCopyrightText: 2018 vasu1124
#
# SPDX-License-Identifier: Apache-2.0

include .env
export

KUBECONFIG:=$(shell echo "$${KUBECONFIG:-~/.kube/config}")

DOCKER_TARGET_PLATFORM:=linux/amd64,linux/arm64 #,linux/arm/v7

BINARY:=introspect

gitVersion:=$(shell git describe --tags --always --dirty --abbrev=0 2>/dev/null || echo "0.0.0-dev")
gitCommit:=$(shell git rev-parse --verify HEAD)
gitTreeState:=$(shell test -z "$$(git status --porcelain 2>/dev/null)" && echo clean || echo dirty)
buildDate:=$(shell date -u +%Y-%m-%dT%H:%M:%SZ)

# Stamp build info into pkg/version (the version number itself comes from the source).
VERSION_PKG:=github.com/vasu1124/introspect/pkg/version
LDFLAGS=-ldflags "-X $(VERSION_PKG).gitCommit=$(gitCommit) -X $(VERSION_PKG).gitTreeState=$(gitTreeState) -X $(VERSION_PKG).buildDate=$(buildDate)"

# Build the project
ifeq ($(shell uname -s), Darwin)
    all=${BINARY}-darwin ${BINARY}-linux docker/alpine.docker
else
    all=${BINARY}-linux docker/alpine.docker
endif
all: ${all}

tlsfiles := kubernetes/introspect/introspect-validatingwh.yaml kubernetes/introspect/introspect-tls.yaml etc/tls/csr.conf etc/tls/server.crt etc/tls/server.key 
.PHONY: tls
tls: ${tlsfiles}
	hack/kube-sign.sh

.PHONY: clean
clean:
	-rm -rf ${BINARY}-* debug kubernetes/k14s/kbld.lock.yaml ocm/.gen

# kubebuilder: Generate manifests e.g. CRD, RBAC etc.
.PHONY: manifests
manifests:
	cd pkg/operator/useless; make manifests

# Generate code
.PHONY: generate
generate:
	cd pkg/operator/useless; make generate

# Run go fmt against code
.PHONY: fmt
fmt:
	go fmt ./...

# Run go vet against code
.PHONY: vet
vet:
	go vet ./...

# Run tests with the race detector (finds unsynchronized shared state)
.PHONY: test
test: fmt vet
	go test -race ./... -coverprofile cover.out

# Check dependencies for known vulnerabilities
.PHONY: vulncheck
vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...


${GOPATH}/bin/cfssl:
	go env
	-mkdir ${GOPATH}/bin
	go get -u github.com/cloudflare/cfssl/cmd/cfssl
	go get -u github.com/cloudflare/cfssl/cmd/cfssljson


# SOURCES := $(shell find . -type f -name '*.go')
# All Go files, and the files they embed (go:embed)
SOURCES := $(shell go list -f '{{$$I:=.Dir}}{{range .GoFiles }}{{$$I}}/{{.}} {{end}}{{range .EmbedFiles }}{{$$I}}/{{.}} {{end}}' ./... )

${BINARY}-linux: ${SOURCES} .env
	CGO_ENABLED=0 GOOS=linux go build ${LDFLAGS} -o ${BINARY}-linux ./cmd

${BINARY}-darwin: ${SOURCES} .env
ifeq ($(shell uname -s), Darwin)
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ${LDFLAGS} -o ${BINARY}-darwin-amd64 ./cmd
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ${LDFLAGS} -o ${BINARY}-darwin-arm64 ./cmd
	lipo -create -output ${BINARY}-darwin ${BINARY}-darwin-amd64 ${BINARY}-darwin-arm64
else
	CGO_ENABLED=0 GOOS=darwin go build ${LDFLAGS} -o ${BINARY}-darwin ./cmd
endif

.PHONY: build
build: ${SOURCES}
	docker build \
		--tag ${OCI}/${ORG}/introspect:${gitVersion} \
		--build-arg gitCommit=${gitCommit} \
		--build-arg gitTreeState=${gitTreeState} \
		--file Dockerfile \
		.
	docker image inspect ${OCI}/${ORG}/introspect:${gitVersion}

.PHONY: buildx
buildx: ${SOURCES}
	docker buildx build \
		--output "type=image,push=false" \
		--platform ${DOCKER_TARGET_PLATFORM} \
		--tag ${OCI}/${ORG}/introspect:${gitVersion} \
		--build-arg gitCommit=${gitCommit} \
		--build-arg gitTreeState=${gitTreeState} \
		--file Dockerfile \
		.
	docker image inspect ${OCI}/${ORG}/introspect:${gitVersion}

.PHONY: deploy
deploy:
	kubernetes/k14s/kapp-deploy.sh

.PHONY: docker
docker: docker/scratch.docker docker/alpine.docker docker/ubuntu.docker

docker/scratch.docker: ${BINARY}-linux docker/Dockerfile.scratch
	docker build -f docker/Dockerfile.scratch \
		--tag ${OCI}/${ORG}/introspect-scratch:${gitVersion} \
		--build-arg http_proxy=${http_proxy} \
		--build-arg https_proxy=${https_proxy} \
		--build-arg no_proxy=${no_proxy} \
		.
	touch docker/scratch.docker

docker/alpine.docker: ${BINARY}-linux docker/Dockerfile.alpine
	docker build -f docker/Dockerfile.alpine \
		--tag ${OCI}/${ORG}/introspect:${gitVersion} \
		--build-arg http_proxy=${http_proxy} \
		--build-arg https_proxy=${https_proxy} \
		--build-arg no_proxy=${no_proxy} \
	 	.
	touch docker/alpine.docker

docker/ubuntu.docker: ${BINARY}-linux docker/Dockerfile.ubuntu
	docker build -f docker/Dockerfile.ubuntu \
		--tag ${OCI}/${ORG}/introspect-ubuntu:${gitVersion} \
		--build-arg http_proxy=${http_proxy} \
		--build-arg https_proxy=${https_proxy} \
		--build-arg no_proxy=${no_proxy} \
	 	.
	touch docker/ubuntu.docker

.PHONY: docker-push
docker-push:
	docker push ${OCI}/${ORG}/introspect:${gitVersion}

.PHONY: kubernetes/k8s-visualizer
kubernetes/k8s-visualizer:
#	original was git clone https://github.com/brendandburns/gcp-live-k8s-visualizer.git
	git clone https://github.com/vasu1124/k8s-visualizer.git kubernetes/k8s-visualizer
	echo ./hack/kube-proxy.sh or kubectl proxy --www=./kubernetes/k8s-visualizer/src -p 8001
	echo open browser with http://localhost:8001/static/

################################################################################
# K8s Cluster

.PHONY: kind-up
kind-up:
	kind create cluster --config kind.yaml --wait 5m --kubeconfig $(KUBECONFIG)
	sed -i 's/127.0.0.1:6443/gateway.docker.internal:6443/g' $(KUBECONFIG)

.PHONY: kind-down
kind-down:
	kind delete cluster 

