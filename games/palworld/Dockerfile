# Base of ipshosting/palworld (cartridge SPEC §16): ipshosting/steam plus libc6-dev (the unversioned libc and libdl names some Unreal servers load).
FROM docker.io/ipshosting/steam:2026.12.01@sha256:49a61f46ab59ced32f977b0ba59b14c66b649348352fd80cf8ed5b506eea5ec4
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends libc6-dev \
	&& rm -rf /var/lib/apt/lists/*
