# Base of ipshosting/sbox (cartridge SPEC §16): ipshosting/steam plus ICU for the .NET runtime the server ships in bin/dotnet (it runs without invariant globalization).
FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends libicu76 \
	&& rm -rf /var/lib/apt/lists/*
