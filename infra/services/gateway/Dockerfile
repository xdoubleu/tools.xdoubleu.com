FROM busybox:1.37@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028 AS tools
FROM ghcr.io/agentgateway/agentgateway:v1.8.1@sha256:d6298255637ec9712b02287d7eb097dc419dd2093b0946567714b51838b9b695
COPY --from=tools /bin/busybox /bin/busybox
COPY config.yaml /config.yaml
COPY entrypoint.sh /entrypoint.sh
EXPOSE 443
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s CMD ["/bin/busybox", "wget", "-q", "--no-check-certificate", "-O", "/dev/null", "https://127.0.0.1/healthz"]
ENTRYPOINT ["/bin/busybox", "sh", "/entrypoint.sh"]
