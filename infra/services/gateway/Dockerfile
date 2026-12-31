FROM busybox:1.38@sha256:850f8d5ddea5167d5818f023fbbf809d9dcffc9d3c844e597e26b27b401ab7d5 AS tools
FROM ghcr.io/agentgateway/agentgateway:v1.8.1@sha256:d6298255637ec9712b02287d7eb097dc419dd2093b0946567714b51838b9b695
COPY --from=tools /bin/busybox /bin/busybox
COPY config.yaml /config.yaml
COPY entrypoint.sh /entrypoint.sh
EXPOSE 443
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s CMD ["/bin/busybox", "wget", "-q", "--no-check-certificate", "-O", "/dev/null", "https://127.0.0.1/healthz"]
ENTRYPOINT ["/bin/busybox", "sh", "/entrypoint.sh"]
