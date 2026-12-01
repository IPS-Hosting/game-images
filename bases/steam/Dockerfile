# ipshosting/steam: the base of the game images of Linux dedicated servers that are installed with steamcmd
# (cartridge SPEC §16). It contains the runtime libraries these servers commonly need and the tools of script stages;
# steamcmd itself is not part of it (the game images copy it from ipshosting/installer). Game-specific packages go into
# a small games/<short>/Dockerfile FROM this image.
#
# No user, HOME, WORKDIR, VOLUME or entrypoint: the platform (ipsd) and `cartridge run` set the user and the data
# directory. The image works on a read-only root filesystem.
#
#   docker build -t ipshosting/steam:dev bases/steam/   (or podman build)
FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

ENV LANG=en_US.UTF-8

RUN export DEBIAN_FRONTEND=noninteractive \
	&& dpkg --add-architecture i386 \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends \
		ca-certificates curl jq unzip tar gzip xz-utils bzip2 procps \
		tzdata locales iproute2 net-tools \
		lib32gcc-s1 lib32stdc++6 libc6:i386 libstdc++6:i386 \
		libsdl2-2.0-0 libcurl4t64 libcurl3t64-gnutls libssl3t64 zlib1g libatomic1 libfontconfig1 \
	&& sed -i 's/^# *en_US.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen \
	&& locale-gen \
	&& rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*
