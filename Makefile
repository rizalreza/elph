# elph build tasks. Native targets need Go, Node, and the Wails CLI; the docker targets
# wrap the same work in containers.

IMAGE ?= elph
TAG ?= dev
VERSION ?= dev

WAILS := $(shell command -v wails 2>/dev/null || echo "$(shell go env GOPATH)/bin/wails")

.DEFAULT_GOAL := help

.PHONY: help
help: ## List available targets
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z0-9_.-]+:.*##/ {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# --- native -------------------------------------------------------------------------------

.PHONY: build
build: ## Build the macOS app bundle (build/bin/elph.app)
	$(WAILS) build

.PHONY: dev
dev: ## Run the app with live frontend reload
	@lsof -ti :34115 | xargs -r kill 2>/dev/null || true
	$(WAILS) dev

.PHONY: test
test: ## Run the Go tests
	go test ./...

.PHONY: vet
vet: ## Run go vet
	go vet ./...

.PHONY: tidy
tidy: ## Tidy Go modules
	go mod tidy

.PHONY: dmg
dmg: ## Build a macOS disk image (dist/elph-$(VERSION).dmg) from the app bundle
	$(WAILS) build
	@rm -rf dist/dmg-stage
	@mkdir -p dist/dmg-stage
	cp -R build/bin/elph.app dist/dmg-stage/elph.app
	ln -s /Applications dist/dmg-stage/Applications
	@rm -f dist/elph-$(VERSION).dmg
	hdiutil create -volname "elph $(VERSION)" -srcfolder dist/dmg-stage \
		-ov -format UDZO dist/elph-$(VERSION).dmg
	@rm -rf dist/dmg-stage
	@echo "Built dist/elph-$(VERSION).dmg"

.PHONY: clean
clean: ## Remove build outputs
	rm -rf build/bin frontend/dist dist node_modules

# --- docker -------------------------------------------------------------------------------

.PHONY: docker-build
docker-build: ## Build the Linux image (Dockerfile runtime target)
	docker build --target runtime -t $(IMAGE):$(TAG) .

.PHONY: docker-test
docker-test: ## Run vet and tests in a Linux container
	docker build --target test -t $(IMAGE):test .

.PHONY: docker-linux-binary
docker-linux-binary: ## Build the Linux binary and copy it out to ./dist
	docker build --target linux-build -t $(IMAGE):linux .
	mkdir -p dist
	docker run --rm --entrypoint /bin/cat $(IMAGE):linux /out/elph > dist/elph
	chmod +x dist/elph

.PHONY: docker-run
docker-run: docker-build ## Run the containerised app (GUI needs an X server or XQuartz)
	docker run --rm -it \
		-e DISPLAY \
		-v /tmp/.X11-unix:/tmp/.X11-unix \
		-v "$(HOME)/.ssh:/root/.ssh:ro" \
		-v elph-data:/root/.config/elph \
		$(IMAGE):$(TAG)

.PHONY: docker-run-headless
docker-run-headless: docker-build ## Run the app against Xvfb inside the container (no host X server)
	docker run --rm \
		-v "$(HOME)/.ssh:/root/.ssh:ro" \
		-v elph-data:/root/.config/elph \
		--entrypoint /usr/bin/xvfb-run \
		$(IMAGE):$(TAG) -a -s "-screen 0 1280x800x24" /usr/local/bin/elph

.PHONY: docker-askpass
docker-askpass: docker-build ## Smoke-test the askpass helper path in the container
	@printf 'secret' > /tmp/elph-askpass
	@chmod 600 /tmp/elph-askpass
	docker run --rm -e ELPH_ASKPASS_FILE=/tmp/askpass \
		-v /tmp/elph-askpass:/tmp/askpass:ro \
		$(IMAGE):$(TAG) --askpass
	@rm -f /tmp/elph-askpass
