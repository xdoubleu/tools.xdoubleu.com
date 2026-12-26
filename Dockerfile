# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# Build context is the repo root because the web build needs web/; paths are
# repo-root-relative.
FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS web-builder

ARG RELEASE=dev
ARG SENTRY_ORG
ARG SENTRY_PROJECT

WORKDIR /app

# npm workspaces: one lockfile at the root.
COPY package.json package-lock.json ./
COPY web/package.json ./web/
# Every moved app's web is a workspace; --parents keeps its path.
COPY --parents apps/*/web/package.json ./
RUN npm ci

# build-api.yml stages the kobo-gateway and factory-runner downloads into
# web/public/downloads before `docker build`; Vite copies public/ into dist/, so
# the api serves them at /downloads/. The .sig is present only on signed (main)
# builds.
COPY web ./web
COPY --parents apps/*/web ./
WORKDIR /app/web

ENV RELEASE=${RELEASE} \
    SENTRY_ORG=${SENTRY_ORG} \
    SENTRY_PROJECT=${SENTRY_PROJECT}
# The auth token is a secret mount (not an ARG) so it never ends up in image
# layers; without it the Sentry plugin skips the source-map upload.
RUN --mount=type=secret,id=sentry_auth_token,env=SENTRY_AUTH_TOKEN \
    npm run build

FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

WORKDIR /app

# wardcase/ is a replace target of go.mod.
COPY wardcase ./wardcase
COPY go.mod go.sum ./
RUN go mod download

COPY apps ./apps
COPY cmd ./cmd
COPY gen ./gen
COPY kit ./kit
COPY platform ./platform

# RELEASE is read from the env at runtime; no -X stamp.
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o ./bin/api ./cmd/api

# distroless/static works because PDF→EPUB is pure Go (go-pdfium's
# WebAssembly backend under wazero, no CGO). "nonroot" is uid/gid 65532.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS server

# May lag RELEASE when kobo-gateway's build cache-hit (see web/lib/env.ts).
ARG KOBO_GATEWAY_RELEASE=dev
ENV KOBO_GATEWAY_RELEASE=${KOBO_GATEWAY_RELEASE} \
    WEB_DIR=/app/web

WORKDIR /app

COPY --from=builder /app/bin/api ./bin/api
COPY --from=web-builder /app/web/dist ./web

EXPOSE 8000

ENTRYPOINT ["/app/bin/api"]
