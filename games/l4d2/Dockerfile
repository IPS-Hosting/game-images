# Base of ipshosting/l4d2 (cartridge SPEC §16): ipshosting/steam plus the 32-bit libraries of srcds (terminfo, ncurses, zlib, curl, SDL2) and gdb (srcds crash handler).
FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends gdb lib32z1 libtinfo6:i386 libncurses6:i386 libcurl3t64-gnutls:i386 libsdl2-2.0-0:i386 \
	&& rm -rf /var/lib/apt/lists/*
