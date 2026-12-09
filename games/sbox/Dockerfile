# Base of ipshosting/sbox (cartridge SPEC §16): ipshosting/steam plus ICU for the .NET runtime the server ships in bin/dotnet (it runs without invariant globalization).
FROM docker.io/ipshosting/steam:2026.12.01@sha256:49a61f46ab59ced32f977b0ba59b14c66b649348352fd80cf8ed5b506eea5ec4
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends libicu76 \
	&& rm -rf /var/lib/apt/lists/*
