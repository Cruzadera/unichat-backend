# goolm: pure-Go olm (no libolm C library).
TAGS := goolm

.PHONY: build test vet

# VERSION is set for releases, e.g. make build VERSION=v0.1.0; otherwise the binary describes its commit.
VERSION ?=

# Telegram app keys (my.telegram.org) to build into the binary, used when config.yaml has none. Never commit them:
# pass them in the environment. The recipe reads them from there, so make doesn't print them.
export TELEGRAM_API_ID TELEGRAM_API_HASH
CONFIG := github.com/whyyor/tuimessenger/internal/config

build:
	go build -tags $(TAGS) -ldflags "-X main.version=$(VERSION) \
		-X $(CONFIG).builtinTelegramAPIID=$$TELEGRAM_API_ID \
		-X $(CONFIG).builtinTelegramAPIHash=$$TELEGRAM_API_HASH" -o unichat-backend ./cmd/unichat-backend

test:
	go test -tags $(TAGS) ./...

vet:
	go vet -tags $(TAGS) ./...
	go vet -tags $(TAGS),devdummy ./...
