FROM cloudflare/cloudflared:2026.12.2@sha256:1984c699f48667554b8249e4f4953bf3d217ec20a9f6974a3770fb79712087e4
# Healthy once connected to Cloudflare; Kamal then stops the previous version.
HEALTHCHECK --interval=10s --timeout=5s --retries=6 CMD ["cloudflared", "tunnel", "--metrics", "127.0.0.1:20241", "ready"]
CMD ["tunnel", "--no-autoupdate", "--metrics", "127.0.0.1:20241", "run"]
