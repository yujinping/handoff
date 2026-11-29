BIN     := handoff
PKG     := github.com/yujinping/handoff
# 版本号取最近 tag（v0.2.8 -> 0.2.8），没有 tag 时退到 0.0.1。
# 不用 git describe --always：那会把 commit 推号（如 30cb167-dirty）当版本号发出去。
VERSION ?= $(or $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//'),0.0.1)
COMMIT  := $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
DATE    := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BIN_DIR ?= $(HOME)/.local/bin
LDFLAGS := -s -w \
	-X $(PKG)/internal/buildinfo.Version=$(VERSION) \
	-X $(PKG)/internal/buildinfo.Commit=$(COMMIT) \
	-X $(PKG)/internal/buildinfo.Date=$(DATE)

PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

.PHONY: build test fmt vet install release clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/$(BIN) ./cmd/handoff

test:
	go test ./...

fmt:
	@out=$$(gofmt -l cmd internal); \
	if [ -n "$$out" ]; then echo "未格式化:"; echo "$$out"; exit 1; fi

vet:
	go vet ./...

# 与 scripts/install.sh 默认值一致：装到 ~/.local/bin，不写 GOPATH/bin，
# 避免同一命令存在两份、旧的那份先被 PATH 命中。
install: build
	install -m 0755 bin/$(BIN) "$(BIN_DIR)/$(BIN)"
	@"$(BIN_DIR)/$(BIN)" --version

release:
	rm -rf dist && mkdir -p dist
	@for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=""; \
		if [ "$$os" = "windows" ]; then ext=".exe"; fi; \
		out="dist/$(BIN)_$(VERSION)_$${os}_$${arch}$${ext}"; \
		echo "building $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
			go build -trimpath -ldflags '$(LDFLAGS)' -o "$$out" ./cmd/handoff || exit 1; \
	done
	@cd dist && shasum -a 256 $(BIN)_* > checksums.txt

clean:
	rm -rf bin dist