# Base of ipshosting/l4d2 (cartridge SPEC §16): ipshosting/steam plus the 32-bit libraries of srcds (terminfo, ncurses, zlib, curl, SDL2) and gdb (srcds crash handler).
FROM docker.io/ipshosting/steam:2026.12.01@sha256:49a61f46ab59ced32f977b0ba59b14c66b649348352fd80cf8ed5b506eea5ec4
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends gdb lib32z1 libtinfo6:i386 libncurses6:i386 libcurl3t64-gnutls:i386 libsdl2-2.0-0:i386 \
	&& rm -rf /var/lib/apt/lists/*
