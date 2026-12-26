FROM alpine:3.16.3 as front

RUN apk add nodejs yarn

WORKDIR /opt

COPY frontend/package.json frontend/yarn.lock ./
RUN yarn install --no-progress --no-interactive && \
    yarn cache clean

COPY frontend ./
RUN yarn build --no-progress



FROM golang:alpine as bot

RUN apk add ca-certificates git gcc musl-dev make

WORKDIR /opt

COPY go.mod go.sum ./
RUN  go mod download

COPY Makefile ./

COPY cmd      cmd
COPY internal internal

ARG GIT_HASH

RUN make test

COPY --from=front /opt/static   /opt/cmd/bot/static
COPY --from=front /opt/template /opt/cmd/bot/template

RUN make bot_build



FROM alpine:latest

WORKDIR /srv

COPY --from=bot /opt/bot ./

CMD /srv/bot
