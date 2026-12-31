SHELL := /bin/bash
IMAGE ?= meiliops:dev
HELM ?= helm
KIND ?= kind
KIND_NAME ?= meiliops
NODE_IMAGE ?= kindest/node:v1.37.0@sha256:a1ed56cfb0e7b93589bdf97c8cd566405a265939e3620fc4f5de89adff580ae5
STACK_BIN := $(CURDIR)/.tools/bin
GEN := go run sigs.k8s.io/controller-tools/cmd/controller-gen@v0.23.0

.PHONY: release-check bootstrap generate manifests fmt lint test test-integration test-e2e kind-up kind-down deploy demo dashboard preview build docker-build helm-package verify
bootstrap:
	bash scripts/install-stack-tools.sh
	go mod download
	cd web && CI=true pnpm install --frozen-lockfile
generate:
	gofmt -w api internal cmd
manifests:
	$(GEN) crd paths=./api/... output:crd:dir=config/crd/bases
	cp config/crd/bases/*.yaml charts/meilisearch-operator/crds/
fmt:
	gofmt -w api internal cmd test
lint:
	$(STACK_BIN)/golangci-lint run ./...
	test -z "$$(gofmt -l api internal cmd test)"
	go vet ./...
	cd web && pnpm exec tsc --noEmit && pnpm exec prettier --check "src/*.{ts,tsx,css}" "e2e/*.ts"
test:
	go test ./...
	cd web && pnpm test
test-integration:
	@test -n "$(KUBEBUILDER_ASSETS)" || (echo "Set KUBEBUILDER_ASSETS to envtest binaries"; exit 1)
	go test -count=1 -tags=integration ./test/integration
test-e2e:
	cd web && pnpm e2e
kind-up:
	$(KIND) create cluster --name $(KIND_NAME) --image $(NODE_IMAGE)
kind-down:
	$(KIND) delete cluster --name $(KIND_NAME)
deploy: docker-build
	$(KIND) load docker-image $(IMAGE) --name $(KIND_NAME)
	$(HELM) upgrade --install meiliops charts/meilisearch-operator --kube-context kind-$(KIND_NAME) --namespace meiliops-system --create-namespace --set image.repository=$(word 1,$(subst :, ,$(IMAGE))) --set image.tag=$(word 2,$(subst :, ,$(IMAGE)))
demo:
	KIND_NAME=$(KIND_NAME) bash scripts/demo.sh
dashboard:
	@mkdir -p bin; go build -o bin/dashboard ./cmd/dashboard; bin/dashboard -local & pid=$$!; trap 'kill $$pid 2>/dev/null || true' EXIT; cd web && ./node_modules/.bin/vite --host 127.0.0.1 --port 3000
preview:
	@python3 scripts/dashboard-fixture.py & pid=$$!; trap 'kill $$pid 2>/dev/null || true' EXIT; cd web && VITE_DEMO=1 ./node_modules/.bin/vite --host 127.0.0.1 --port 3000
build:
	mkdir -p bin
	go build -o bin/manager ./cmd/manager
	go build -o bin/backup-agent ./cmd/backup-agent
	go build -o bin/dashboard ./cmd/dashboard
	cd web && pnpm build
docker-build:
	docker build -t $(IMAGE) .
helm-package:
	$(HELM) lint charts/meilisearch-operator
	mkdir -p bin
	$(HELM) package charts/meilisearch-operator --destination bin
verify: lint test
	cd web && pnpm build
	$(HELM) lint charts/meilisearch-operator
	$(HELM) template meiliops charts/meilisearch-operator > /dev/null

release-check:
	$(STACK_BIN)/goreleaser check

.PHONY: test-kind
test-kind:
	bash test/e2e/kind.sh
