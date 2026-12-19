# Build va testlar (Linux/macOS yoki Windows'da Git Bash + make). Windows agent: build.ps1.
#
#   make test                                   barcha testlar (e2e — DB/Redis env berilsa)
#   make server VERSION=1.2.0                   dist/school-server (Linux serverda: deploy/update.sh)
#   make agent VERSION=1.2.0 RELEASE_PUBKEY=$(cat release.pub)
#   make packages-linux VERSION=1.2.0           agent .deb/.rpm (nfpm kerak)
#   make sqlc                                   SQL so'rovlaridan Go kodini qayta generatsiya
#
# Windows installer: Windows'da `iscc` bilan (installer/windows/schoolagent.iss) — build.ps1 yoki CI.

VERSION        ?= 0.0.0-dev
RELEASE_PUBKEY ?=
VERSION_PKG    := github.com/yusufturaev707/agent-school-pc/internal/agent/version
AGENT_LDFLAGS  := -s -w -X $(VERSION_PKG).Version=$(VERSION) -X $(VERSION_PKG).ReleasePublicKey=$(RELEASE_PUBKEY)

# Static binary: tashqi runtime/kutubxona talab qilinmaydi
export CGO_ENABLED=0

TARGETS := windows/amd64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: test server agent sqlc clean packages-linux $(TARGETS)

test:
	go vet ./...
	go test ./...

server:
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o dist/school-server ./cmd/server

agent: $(TARGETS)

$(TARGETS):
	$(eval GOOS := $(word 1,$(subst /, ,$@)))
	$(eval GOARCH := $(word 2,$(subst /, ,$@)))
	$(eval EXT := $(if $(filter windows,$(GOOS)),.exe,))
	GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(AGENT_LDFLAGS)" \
		-o dist/$(GOOS)-$(GOARCH)/agent$(EXT) ./cmd/agent
	GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags "$(AGENT_LDFLAGS)" \
		-o dist/$(GOOS)-$(GOARCH)/guardian$(EXT) ./cmd/guardian

packages-linux: linux/amd64 linux/arm64
	for arch in amd64 arm64; do \
		for fmt in deb rpm; do \
			VERSION=$(VERSION) GOARCH=$$arch nfpm pkg --config installer/linux/nfpm.yaml --packager $$fmt --target dist/; \
		done; \
	done

sqlc:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate

clean:
	rm -rf dist
