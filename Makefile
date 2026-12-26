.PHONY: test demo build

test:
	node --check cmd/bot/web/club.js
	go vet ./...
	go test -race -count=1 -timeout 60s ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.GitHash=$(GIT_HASH) -X main.BuildDate=$(shell date -u +%FT%TZ)" -o bot ./cmd/bot

demo:
	@bash deploy/demo.sh
