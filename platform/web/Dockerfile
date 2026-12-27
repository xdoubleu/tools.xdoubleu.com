# syntax=docker/dockerfile:1
# The server that renders pages without JavaScript. Build context is the repo
# root: pages live in apps/<app>/web and share web/'s components.
FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS builder
WORKDIR /app
COPY package.json package-lock.json ./
COPY web/package.json ./web/
COPY --parents apps/*/web/package.json platform/web/package.json ./
RUN npm ci
COPY config/pages.json ./config/
COPY web ./web
COPY --parents apps/*/web platform/web ./
# The macOS downloads staged in web/public belong to the api's image.
RUN rm -rf web/public/downloads && npm run build -w platform/web

# Only what the running server needs, not the other workspaces' packages.
FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS packages
WORKDIR /app
COPY package.json package-lock.json ./
COPY web/package.json ./web/
COPY --parents apps/*/web/package.json platform/web/package.json ./
RUN npm ci --omit=dev -w platform/web

FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33
WORKDIR /app/platform/web
ENV NODE_ENV=production TZ=Europe/Brussels PORT=3000
COPY --from=packages /app/node_modules /app/node_modules
COPY --from=builder /app/platform/web/package.json ./
COPY --from=builder /app/platform/web/build ./build
USER node
EXPOSE 3000
CMD ["node", "/app/node_modules/@react-router/serve/dist/cli.js", "./build/server/index.js"]
