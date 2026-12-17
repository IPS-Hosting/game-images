# Base of ipshosting/tf2 (cartridge SPEC §16): ipshosting/steam plus the libraries of srcds (64-bit terminfo and ncurses, the 32-bit ones, zlib, curl and SDL2 of the 32-bit tools) and gdb (srcds crash handler).
FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends gdb lib32z1 libtinfo6 libtinfo6:i386 libncurses6 libncurses6:i386 libcurl3t64-gnutls:i386 libsdl2-2.0-0:i386 \
	&& rm -rf /var/lib/apt/lists/*
