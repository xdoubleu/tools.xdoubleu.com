# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# The server that renders pages without JavaScript (target `pages`), and an app on
# its own: that server behind the app's Go program (target `app`, with APP the
# app's folder under apps/<app>/api/cmd). Build context is the repo root: pages
# live in apps/<app>/web and share common/web/ui's components.
FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS builder
WORKDIR /app
COPY package.json package-lock.json ./
COPY common/web/ui/package.json ./common/web/ui/
COPY common/web/server/package.json ./common/web/server/
COPY --parents apps/*/web/package.json ./
RUN npm ci
COPY common/web/ui ./common/web/ui
COPY common/web/server ./common/web/server
COPY scripts/images/generate_icons.mjs ./scripts/images/generate_icons.mjs
COPY --parents apps/*/web ./
ARG APP
RUN APP=${APP} npm run build -w common/web/server

# Only what the running server needs, not the other workspaces' packages.
FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS packages
WORKDIR /app
COPY package.json package-lock.json ./
COPY common/web/ui/package.json ./common/web/ui/
COPY common/web/server/package.json ./common/web/server/
COPY --parents apps/*/web/package.json ./
RUN npm ci --omit=dev -w common/web/server

FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS pages
ARG APP
ARG KOBO_GATEWAY_RELEASE=dev
WORKDIR /app/common/web/server
ENV NODE_ENV=production PORT=3000 APP=${APP} KOBO_GATEWAY_RELEASE=${KOBO_GATEWAY_RELEASE}
COPY --from=packages /app/node_modules /app/node_modules
COPY --from=builder /app/common/web/server/package.json ./
COPY --from=builder /app/common/web/server/build ./build
USER node
EXPOSE 3000
CMD ["node", "/app/node_modules/@react-router/serve/dist/cli.js", "./build/server/index.js"]

FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS program
ARG APP
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY common/api ./common/api
COPY apps ./apps
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -ldflags="-w -s" -o /program ./apps/${APP}/api/cmd

# The program starts the page server, which is only reachable through it.
FROM pages AS app
ARG APP
COPY --from=program /program /program
# Its own icon in place of the shared one.
COPY apps/${APP}/web/icon.svg ./build/client/icon.svg
EXPOSE 8000
HEALTHCHECK --start-period=30s --start-interval=1s CMD ["wget", "-qO", "/dev/null", "http://127.0.0.1:8000/healthz"]
ENTRYPOINT ["/program"]
# Not inherited next to an entrypoint.
CMD ["node", "/app/node_modules/@react-router/serve/dist/cli.js", "./build/server/index.js"]
