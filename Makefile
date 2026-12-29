GO ?= go

export CGO_ENABLED := 0
export GOOS := $(shell "$(GO)" env GOOS)
export GOARCH := $(shell "$(GO)" env GOARCH)

ARCH_amd64 := x64
ARCH_386 := x86
ARCH := $(or $(ARCH_$(GOARCH)),$(GOARCH))

BINARY := distconv-$(GOOS)-$(ARCH)$(if $(filter windows,$(GOOS)),.exe)

.PHONY: build test check

build:
	"$(GO)" build -trimpath -ldflags="-s -w" -o "$(BINARY)" .

test:
	"$(GO)" test ./...

check: test build
	./$(BINARY) unarchive --help
