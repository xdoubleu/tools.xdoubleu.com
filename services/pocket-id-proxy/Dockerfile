# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
# Build context is the repo root; paths are repo-root-relative.
FROM golang:1.27-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY common/api/clients/pocketidapi ./common/api/clients/pocketidapi
COPY services/pocket-id-proxy ./services/pocket-id-proxy

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o ./bin/pocket-id-proxy ./services/pocket-id-proxy

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

WORKDIR /app

COPY --from=builder /app/bin/pocket-id-proxy ./bin/pocket-id-proxy

EXPOSE 8080

ENTRYPOINT ["/app/bin/pocket-id-proxy"]
