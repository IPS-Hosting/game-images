# Game image ipshosting/<short> of a game definition (cartridge SPEC §16): the base image of the game plus
# the cartridge runner, the definition and, for steamcmd games, steamcmd. Entrypoint: cartridge run. The platform driver
# (ipsd) runs the same image with its own start plan.
#
# Built from the repository root by internal/build: `cartridge build games/<short>` locally, `cartridge catalog build
# <entry>` in .github/workflows/images.yml.
#
# Build arguments:
#   BASE          base image (a pinned external image or the image built from the build context)
#   SHORT         game short (games/<SHORT>/game.yaml)
#   VARIANT       value of the image variant setting ("" without variants)
#   STEAMCMD      1: copy steamcmd of the installer image (/opt/cartridge) and install its 32-bit libraries
#   INSTALLER     installer image (cartridge.DefaultInstallerImage, always set by cartridge build)
#   FINGERPRINT   build fingerprint (label, see `cartridge catalog plan`)
#   BASE_COMMAND  JSON argv of the base image (label and /cartridge/base-command.json)
ARG BASE
ARG INSTALLER=docker.io/ipshosting/installer:latest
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

# Tools of script stages (SPEC §8: curl, jq, unzip, tar, xz) and the 32-bit libraries of steamcmd. Only what is missing
# is installed, with the package manager of the base: apt-get (Debian, Ubuntu), apk (Alpine) or microdnf/dnf/yum (Oracle
# Linux and other RPM bases, e.g. the GraalVM variants of itzg/minecraft-server). Other bases must bring the tools.
RUN set -eu; \
	missing=""; for tool in curl jq unzip tar xz; do command -v "$tool" >/dev/null 2>&1 || missing="$missing $tool"; done; \
	lib32=0; if [ "$STEAMCMD" = 1 ] && [ ! -e /usr/lib32/libstdc++.so.6 ] && [ ! -e /lib32/libstdc++.so.6 ]; then lib32=1; fi; \
	if [ -n "$missing" ] || [ "$lib32" = 1 ]; then \
		if command -v apt-get >/dev/null 2>&1; then \
			export DEBIAN_FRONTEND=noninteractive; apt-get update; \
			apt-get install -y --no-install-recommends ca-certificates curl jq unzip tar gzip xz-utils; \
			if [ "$lib32" = 1 ]; then apt-get install -y --no-install-recommends lib32gcc-s1 lib32stdc++6 || apt-get install -y --no-install-recommends lib32gcc1 lib32stdc++6; fi; \
			rm -rf /var/lib/apt/lists/*; \
		elif command -v apk >/dev/null 2>&1; then \
			apk add --no-cache ca-certificates curl jq unzip tar xz; \
		elif rpm=$(command -v microdnf || command -v dnf || command -v yum); then \
			if [ "$lib32" = 1 ]; then echo "steamcmd needs 32-bit libraries, which this RPM base does not provide" >&2; exit 1; fi; \
			"$rpm" install -y $missing; "$rpm" clean all; \
		else \
			echo "the base image has no apt-get, apk, microdnf, dnf or yum to install the tools of script stages:$missing" >&2; exit 1; \
		fi; \
	fi

# A passwd entry for the default PUID 1000, unless the base has one (the user of a yolk): libraries look the user up and
# crash without one, e.g. the PlayFab library of Valheim reads the home directory with getpwuid in a static initializer
# (BumblelionLogger, a null pointer). The bases of the repository have no user of their own.
RUN set -eu; \
	if ! grep -q '^[^:]*:[^:]*:1000:' /etc/passwd; then \
		grep -q '^[^:]*:[^:]*:1000:' /etc/group || echo 'ips-hosting:x:1000:' >> /etc/group; \
		echo 'ips-hosting:x:1000:1000::/home/ips-hosting:/bin/sh' >> /etc/passwd; \
	fi

# steamcmd in a directory of its own: files of the base image stay untouched (the cartridge runner sets STEAMCMD_DIR and PATH for
# the install stages).
COPY --from=steamcmd /opt/steamcmd /opt/cartridge/steamcmd
COPY --from=steamcmd /usr/local/bin/steamcmd /opt/cartridge/bin/steamcmd
COPY --from=cartridge /out/cartridge /usr/local/bin/cartridge
COPY games/${SHORT}/game.yaml /cartridge/game.yaml
RUN printf '%s' "$BASE_COMMAND" > /cartridge/base-command.json; \
	if [ "$STEAMCMD" != 1 ]; then rm -rf /opt/cartridge/steamcmd /opt/cartridge/bin; fi

ENV CARTRIDGE_VARIANT=${VARIANT}
# Variables of the base image (incl. the one above) are not settings, unless the user changes them.
RUN ["/usr/local/bin/cartridge", "snapshot-env", "/cartridge/image-env.json"]

LABEL org.opencontainers.image.source="https://github.com/IPS-Hosting/game-images" \
	org.opencontainers.image.url="https://github.com/IPS-Hosting/game-images/tree/main/games/${SHORT}" \
	com.ips-hosting.cartridge.fingerprint="${FINGERPRINT}" \
	com.ips-hosting.cartridge.base-command="${BASE_COMMAND}"

ENTRYPOINT ["/usr/local/bin/cartridge", "run"]
CMD []
