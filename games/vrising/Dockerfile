# Base of ipshosting/vrising (cartridge SPEC §16): ipshosting/steam plus Wine (64-bit and the 32-bit part of the
# WoW64 setup) and Xvfb for the Windows-only dedicated server. Wine comes from Debian trixie, not from WineHQ: the
# packages move with the pinned Debian base of ipshosting/steam and need no third-party apt repository. xvfb-run needs
# xauth, a recommendation of xvfb that --no-install-recommends leaves out.
FROM docker.io/ipshosting/steam:2026.12.01@sha256:49a61f46ab59ced32f977b0ba59b14c66b649348352fd80cf8ed5b506eea5ec4
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends wine wine64 wine32:i386 xvfb xauth winbind \
	&& rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*
