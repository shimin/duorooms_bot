.PHONY: test demo build

test:
	node --check cmd/bot/web/club.js
	node --check cmd/bot/dj/mixer.js
	node --check cmd/bot/web/deck.js
	node --test tests/mixer.test.cjs
	go vet ./...
	go test -race -count=1 -timeout 60s ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.GitHash=$(GIT_HASH) -X main.BuildDate=$(shell date -u +%FT%TZ)" -o bot ./cmd/bot

demo:
	@bash deploy/demo.sh
