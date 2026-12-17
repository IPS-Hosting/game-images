# Base of ipshosting/scpsl (cartridge SPEC §16): ipshosting/steam plus Mono (the server), ICU (LocalAdmin is a .NET
# program) and libgdiplus (needed by popular plugins).
FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends mono-runtime libgdiplus libicu76 \
	&& rm -rf /var/lib/apt/lists/*
