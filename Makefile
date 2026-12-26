FRONT=./frontend
BOT_BIN=bot
BOT_CMD=./cmd/bot

BUILD_DATE=$(shell date +%FT%T%z)

LDFLAGS=-X main.GitHash=${GIT_HASH} -X main.BuildDate=${BUILD_DATE}


.PHONY: pull prepare test front front_build bot_front_build bot_build bot_full_build bot

pull:
	go mod download
	cd ${FRONT} && yarn install --frozen-lockfile

prepare: pull
	test -e config.bot.yml || (umask 077 && cp deploy/local.bot.config.yml config.bot.yml)

test:
	go vet ./...
	go test -cover -race -v ./...

front:
	cd ${FRONT} && yarn dev

front_build:
	rm -rf ${FRONT}/static ${FRONT}/template
	cd ${FRONT} && NODE_OPTIONS=--openssl-legacy-provider yarn build

bot_front_build: front_build
	rm -rf ${BOT_CMD}/static
	mv ${FRONT}/static ${BOT_CMD}
	touch ${BOT_CMD}/static/keep
	mv -f ${FRONT}/template/* ${BOT_CMD}/template
	rmdir ${FRONT}/template

bot_build:
	go build -ldflags "${LDFLAGS}" -o ${BOT_BIN} ${BOT_CMD}

bot_full_build: bot_front_build bot_build

bot:
	@ \
	BOT_CONFIG=config.bot.yml \
	go run -ldflags "${LDFLAGS}" ${BOT_CMD}
