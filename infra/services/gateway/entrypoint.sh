#!/bin/sh
# agentgateway reads its TLS certificate and key from files; take them from the
# deploy secrets so a rotated certificate ships with the container.
set -eu
umask 077
/bin/busybox mkdir -p /tmp/agentgateway
printf '%s\n' "${ORIGIN_CERT_PEM:?ORIGIN_CERT_PEM is required}" >/tmp/agentgateway/cert.pem
printf '%s\n' "${ORIGIN_KEY_PEM:?ORIGIN_KEY_PEM is required}" >/tmp/agentgateway/key.pem
exec /app/agentgateway -f /config.yaml "$@"
