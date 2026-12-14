# Base of ipshosting/palworld (cartridge SPEC §16): ipshosting/steam plus libc6-dev (the unversioned libc and libdl names some Unreal servers load).
FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends libc6-dev \
	&& rm -rf /var/lib/apt/lists/*
