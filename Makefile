.PHONY: build test vet run ui e2e release
BUILT = $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
build: ui
	go build -tags embedui -trimpath -ldflags="-s -w -X github.com/Eganathan/sethu/internal/platform.Version=$(or $(BUILT),dev)" -o sethu ./cmd/sethu
test:
	go test ./...
vet:
	go vet ./...
run: build
	SETHU_GITHUB_SECRET=local-dev-secret ./sethu -config config.example.json

ui:
	cd ui && npm ci && npm run build

# A browser walk through every screen, against a throwaway server.
e2e: ui
	d=$$(mktemp -d) && go build -o $$d/sethu ./cmd/sethu && E2E_DIR=$$d UI_DIR=$(CURDIR)/ui/dist node tests/e2e.mjs

# Release files: one program per system with the UI inside, and checksums.
VERSION ?= 0.0.0-local
release: ui
	rm -rf dist && mkdir -p dist
	for t in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do \
		GOOS=$${t%/*} GOARCH=$${t#*/} CGO_ENABLED=0 go build -tags embedui -trimpath \
			-ldflags="-s -w -X github.com/Eganathan/sethu/internal/platform.Version=$(VERSION)" -o dist/sethu ./cmd/sethu && \
		COPYFILE_DISABLE=1 tar --no-xattrs -czf dist/sethu-$${t%/*}-$${t#*/}.tar.gz -C dist sethu && rm dist/sethu || exit 1; \
	done
	cp deploy/install.sh dist/
	cd dist && { command -v sha256sum >/dev/null && sha256sum *.tar.gz || shasum -a 256 *.tar.gz; } > checksums.txt
