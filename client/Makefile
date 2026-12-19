# Agent build (Linux/macOS yoki Windows'da Git Bash + make).
#
#   make test
#   make build VERSION=1.2.0 RELEASE_PUBKEY=$(cat release.pub)
#   make packages-linux VERSION=1.2.0           (nfpm kerak)
#
# Windows installer: Windows'da `iscc` bilan (installer/windows/schoolagent.iss) — CI qiladi.

VERSION        ?= 0.0.0-dev
RELEASE_PUBKEY ?=
LDFLAGS := -s -w \
	-X schoolagent/internal/version.Version=$(VERSION) \
	-X schoolagent/internal/version.ReleasePublicKey=$(RELEASE_PUBKEY)

# Static binary: tashqi runtime/kutubxona talab qilinmaydi (spec 3.1)
export CGO_ENABLED=0

TARGETS := windows/amd64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: test build clean packages-linux

test:
	go vet ./...
	go test ./...

build: $(TARGETS)

$(TARGETS):
	$(eval GOOS := $(word 1,$(subst /, ,$@)))
	$(eval GOARCH := $(word 2,$(subst /, ,$@)))
	$(eval EXT := $(if $(filter windows,$(GOOS)),.exe,))
	GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" \
		-o dist/$(GOOS)-$(GOARCH)/agent$(EXT) ./cmd/agent
	GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(LDFLAGS)" \
		-o dist/$(GOOS)-$(GOARCH)/guardian$(EXT) ./cmd/guardian

packages-linux: linux/amd64 linux/arm64
	for arch in amd64 arm64; do \
		for fmt in deb rpm; do \
			VERSION=$(VERSION) GOARCH=$$arch nfpm pkg --config installer/linux/nfpm.yaml --packager $$fmt --target dist/; \
		done; \
	done

clean:
	rm -rf dist
