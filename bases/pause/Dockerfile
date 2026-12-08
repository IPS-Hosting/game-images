# ipshosting/pause: PID 1 of the pod of a game server on the platform (ipsd). The infra container owns the network
# namespace (ports, DNS) and the PID namespace that the game and the workspace container join; pause collects their
# orphans and exits on SIGTERM. Built from tools/ (cmd/pause), static, on an empty image.
#
# USER is nobody; ipsd runs the container as the user of the game server, with a read-only root filesystem.
#
#   docker build --build-context tools=tools -t ipshosting/pause:dev bases/pause/   (from the repository root; or podman build)
FROM docker.io/library/golang:1.26-trixie@sha256:f9e99477a80ccd7adfb69780510b22c7249ce9169885f18aa762cd886e75e018 AS build
WORKDIR /src
COPY --from=tools . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/pause ./cmd/pause

FROM scratch
COPY --from=build /out/pause /pause
USER 65534:65534
ENTRYPOINT ["/pause"]
