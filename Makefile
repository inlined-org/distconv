GO ?= go

export CGO_ENABLED := 0
export GOOS := $(shell "$(GO)" env GOOS)
export GOARCH := $(shell "$(GO)" env GOARCH)

BINARY := distconv-$(GOOS)-$(GOARCH)$(if $(filter windows,$(GOOS)),.exe)

.PHONY: build test check

build:
	"$(GO)" build -trimpath -ldflags="-s -w" -o "$(BINARY)" .

test:
	"$(GO)" test ./...

check: test build
	./$(BINARY) unarchive --help
