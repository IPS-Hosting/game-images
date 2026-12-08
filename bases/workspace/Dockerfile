# ipshosting/workspace: the on-demand workspace container of a game server on the platform (ipsd): shells and commands
# over SSH and the web terminal, VS Code Remote-SSH and port forwarding. It joins the network and PID namespaces of the
# pod (ipshosting/pause) and mounts the data directory of the game server like the game container.
#
# ipsd runs it as the user of the game server with a read-only root filesystem, HOME in the data directory
# (/home/ips-hosting/.ips-hosting/workspace/home) and a tmp directory of its own at /tmp. Tools that users install go to
# HOME (npm prefix and PATH: /etc/profile.d/ips-workspace.sh, read by the login shells of ipsd).
#
#   docker build --build-context tools=tools -t ipshosting/workspace:dev bases/workspace/   (from the repository root; or podman build)
FROM docker.io/library/golang:1.26-trixie@sha256:f9e99477a80ccd7adfb69780510b22c7249ce9169885f18aa762cd886e75e018 AS build
WORKDIR /src
COPY --from=tools . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/ips-workspace ./cmd/ips-forward

FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

ENV LANG=en_US.UTF-8

RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends \
		bash ca-certificates curl git openssh-client \
		nodejs npm python3 python3-venv \
		ripgrep jq less nano vim-tiny procps htop tmux \
		zip unzip xz-utils tar rsync iproute2 locales \
	&& sed -i 's/^# *en_US.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen \
	&& locale-gen \
	&& rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

COPY profile.sh /etc/profile.d/ips-workspace.sh
COPY --from=build /out/ips-workspace /out/ips-forward /usr/local/bin/

USER 65534:65534
CMD ["/usr/local/bin/ips-workspace", "hold"]
