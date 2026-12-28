# slim: without the bundled speech and embedding models, over a gigabyte.
FROM ghcr.io/open-webui/open-webui:v0.14.3-slim@sha256:89dc128359c27d7380dc6096b03a53d3a5e9740289e859086b25acd1a3762b47
# Upstream runs as root. These two folders are all it writes to, besides /tmp.
RUN chown -R 65532:65532 /app/backend/data /app/backend/open_webui/static
ENV HOME=/tmp
USER 65532:65532
