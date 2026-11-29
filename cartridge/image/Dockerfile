# Standalone image ipshosting/<short> of a game definition (cartridge SPEC §10): the base image of the game plus
# the cartridge runner, the definition and, for steamcmd games, steamcmd. Entrypoint: cartridge run. The platform engine
# (ipsd) runs the same image with its own start plan.
#
# Built by .github/workflows/images.yml from the repository root, e.g.
#
#   (cd cartridge && go run ./cmd/cartridge images plan -root .. -all -only valheim)   # matrix entry
#   mkdir -p .build && echo '["/bin/sh"]' > .build/base-command.json
#   podman build -f cartridge/image/Dockerfile --build-arg BASE=<base> --build-arg SHORT=valheim \
#     --build-arg STEAMCMD=1 --build-arg INSTALLER=<installer> -t ipshosting/valheim .
#
# Build arguments:
#   BASE          base image (a pinned external image or the image built from the build context)
#   SHORT         game short (games/<SHORT>/game.yaml)
#   VARIANT       value of the image variant setting ("" without variants)
#   STEAMCMD      1: copy steamcmd of the installer image (/opt/cartridge) and install its 32-bit libraries
#   INSTALLER     installer image (cartridge.DefaultInstallerImage)
#   FINGERPRINT   build fingerprint (label, see `cartridge images plan`)
#   BASE_COMMAND  JSON argv of the base image (label; also in .build/base-command.json)
ARG BASE
ARG INSTALLER=docker.io/ipshosting/installer:v1
ARG STEAMCMD=0

FROM docker.io/library/golang:1.26-trixie@sha256:f9e99477a80ccd7adfb69780510b22c7249ce9169885f18aa762cd886e75e018 AS cartridge
WORKDIR /src
COPY cartridge/go.mod cartridge/go.sum ./
RUN go mod download
COPY cartridge/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/cartridge ./cmd/cartridge

# steamcmd only for steamcmd games: STEAMCMD selects the stage.
FROM ${INSTALLER} AS steamcmd-1
FROM cartridge AS steamcmd-0
RUN mkdir -p /opt/steamcmd /usr/local/bin && touch /usr/local/bin/steamcmd
FROM steamcmd-${STEAMCMD} AS steamcmd

FROM ${BASE}
ARG SHORT
ARG VARIANT=""
ARG STEAMCMD=0
ARG FINGERPRINT=""
ARG BASE_COMMAND="[]"
USER root

# Tools of script stages (SPEC §3.2: curl, jq, unzip, tar, xz) and the 32-bit libraries of steamcmd. Bases without
# apt or apk must bring them.
RUN set -eu; \
	missing=0; for tool in curl jq unzip tar xz; do command -v "$tool" >/dev/null 2>&1 || missing=1; done; \
	if [ "$STEAMCMD" = 1 ] && [ ! -e /usr/lib32/libstdc++.so.6 ] && [ ! -e /lib32/libstdc++.so.6 ]; then missing=1; fi; \
	if [ "$missing" = 1 ]; then \
		if command -v apt-get >/dev/null 2>&1; then \
			export DEBIAN_FRONTEND=noninteractive; apt-get update; \
			apt-get install -y --no-install-recommends ca-certificates curl jq unzip tar gzip xz-utils; \
			if [ "$STEAMCMD" = 1 ]; then apt-get install -y --no-install-recommends lib32gcc-s1 lib32stdc++6 || apt-get install -y --no-install-recommends lib32gcc1 lib32stdc++6; fi; \
			rm -rf /var/lib/apt/lists/*; \
		elif command -v apk >/dev/null 2>&1; then \
			apk add --no-cache ca-certificates curl jq unzip tar xz; \
		else \
			echo "the base image has neither apt-get nor apk to install the tools of script stages" >&2; exit 1; \
		fi; \
	fi

# steamcmd in a directory of its own: files of the base image stay untouched (the cartridge runner sets STEAMCMD_DIR and PATH for
# the install stages).
COPY --from=steamcmd /opt/steamcmd /opt/cartridge/steamcmd
COPY --from=steamcmd /usr/local/bin/steamcmd /opt/cartridge/bin/steamcmd
COPY --from=cartridge /out/cartridge /usr/local/bin/cartridge
COPY games/${SHORT}/game.yaml /cartridge/game.yaml
COPY .build/base-command.json /cartridge/base-command.json
RUN if [ "$STEAMCMD" != 1 ]; then rm -rf /opt/cartridge/steamcmd /opt/cartridge/bin; fi

ENV CARTRIDGE_VARIANT=${VARIANT}
# Variables of the base image (incl. the one above) are not settings, unless the user changes them.
RUN ["/usr/local/bin/cartridge", "snapshot-env", "/cartridge/image-env.json"]

LABEL org.opencontainers.image.source="https://github.com/IPS-Hosting/game-images" \
	org.opencontainers.image.url="https://github.com/IPS-Hosting/game-images/tree/main/games/${SHORT}" \
	io.ips-hosting.cartridge.fingerprint="${FINGERPRINT}" \
	io.ips-hosting.cartridge.base-command="${BASE_COMMAND}"

ENTRYPOINT ["/usr/local/bin/cartridge", "run"]
CMD []
