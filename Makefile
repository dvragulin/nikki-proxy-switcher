GO ?= go
VERSION ?= v1.0.1
PLATFORMS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64
BINARIES := $(addprefix nikki-proxy-switcher-$(VERSION)-,$(subst /,-,$(PLATFORMS)))

.PHONY: release build fmt vet test race check
build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/nikki-proxy-switcher ./cmd/nikki-proxy-switcher

fmt:
	$(GO) fmt ./...
vet:
	$(GO) vet ./...
test:
	$(GO) test ./...
race:
	$(GO) test -race ./...
check:
	$(MAKE) fmt
	$(MAKE) vet
	$(MAKE) test
	$(MAKE) race
	$(MAKE) build

# Local builds only. No signing, upload or publishing.
release:
	@set -e; for target in $(PLATFORMS); do \
	  os=$${target%/*}; arch=$${target#*/}; \
	  echo "Building $$os/$$arch"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch $(GO) build -trimpath \
	    -ldflags "-s -w -X main.version=$(VERSION)" \
	    -o "dist/nikki-proxy-switcher-$(VERSION)-$$os-$$arch" ./cmd/nikki-proxy-switcher; \
	done
	cd dist && shasum -a 256 $(BINARIES) > SHA256SUMS

.PHONY: package
package: release
	@set -eu; out="dist/packages/$(VERSION)"; mkdir -p "$$out"; \
	  stage=$$(mktemp -d); trap 'rm -rf "$$stage"' EXIT; \
	  for name in $(BINARIES); do \
	    dir="$$stage/$$name"; mkdir -p "$$dir/examples"; \
	    cp "dist/$$name" "$$dir/nikki-proxy-switcher"; \
	    cp LICENSE README.md "$$dir/"; \
	    install -m 644 examples/config.example.yaml "$$dir/examples/"; \
	    COPYFILE_DISABLE=1 tar -czf "$$out/$$name.tar.gz" -C "$$stage" "$$name"; \
	  done; \
	  cd "$$out"; shasum -a 256 $(addsuffix .tar.gz,$(BINARIES)) > SHA256SUMS
