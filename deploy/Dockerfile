# The production image: one static binary with the web apps and the documentation embedded, on
# distroless (no shell, no package manager). deploy/build.sh builds the binaries on the build machine
# (bin/idp-linux-<arch>, after the web apps and the docs) and runs this file with bin/ as the whole
# build context: the image is only the copy of the binary for the target arch.
#
#   deploy/build.sh                       # what CI runs; the script is the build definition
#
# At run time:
#   /data    the SQLite database (IDP_DATABASE_URL defaults to sqlite:/data/idp.db); a volume
#   /config  settings file and theme images (IDP_SETTINGS_FILE=/config/settings.yaml), read-only
# Both belong to the distroless nonroot user (uid/gid 65532). The image has no HEALTHCHECK: there is
# no shell to run one. Probe GET /livez and /readyz on :8080 from the orchestrator or the proxy.
#
# TARGETARCH is set by BuildKit per platform; the binary for it is picked by name.

# The demo relying party image (TARGET=rp): backend/cmd/rp as the entrypoint and backend/scripts/seed
# as /seed, for demo stacks that share the idp's SQLite volume. Never part of the release image.
FROM gcr.io/distroless/static-debian12:nonroot AS rp
ARG TARGETARCH
COPY bin/rp-linux-${TARGETARCH} /rp
COPY bin/seed-linux-${TARGETARCH} /seed
COPY --chown=65532:65532 bin/runtime/data /data
ENV RP_LISTEN_ADDR=:8080 IDP_DATABASE_URL=sqlite:/data/idp.db
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/rp"]

# The production image, the last stage so the default target. The run-time directories are copied in
# (distroless has no mkdir); ownership is set on copy, so a fresh named volume on /data inherits it and
# SQLite can create its file.
FROM gcr.io/distroless/static-debian12:nonroot AS idp
ARG TARGETARCH
COPY bin/idp-linux-${TARGETARCH} /idp
COPY --chown=65532:65532 bin/runtime/data /data
COPY --chown=65532:65532 bin/runtime/config /config
ENV IDP_LISTEN_ADDR=:8080 IDP_DATABASE_URL=sqlite:/data/idp.db
VOLUME /data
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/idp"]
