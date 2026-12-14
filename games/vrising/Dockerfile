# Base of ipshosting/vrising (cartridge SPEC §16): ipshosting/steam plus Wine (64-bit and the 32-bit part of the
# WoW64 setup) and Xvfb for the Windows-only dedicated server. Wine comes from Debian trixie, not from WineHQ: the
# packages move with the pinned Debian base of ipshosting/steam and need no third-party apt repository. xvfb-run needs
# xauth, a recommendation of xvfb that --no-install-recommends leaves out.
FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends wine wine64 wine32:i386 xvfb xauth winbind \
	&& rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*
