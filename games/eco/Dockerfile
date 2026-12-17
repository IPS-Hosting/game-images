# Base of ipshosting/eco (cartridge SPEC §16): ipshosting/steam plus the ASP.NET Core 8 runtime of the server,
# libgdiplus and ICU (globalization of .NET).
FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
COPY --from=mcr.microsoft.com/dotnet/aspnet:8.0.34@sha256:dccacae9e0e103b5d3ba5fbe442dd8d3316b990cd8f2ec9be0a0ec9db0c0e520 /usr/share/dotnet /usr/share/dotnet
ENV DOTNET_ROOT=/usr/share/dotnet
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends libgdiplus libicu76 \
	&& rm -rf /var/lib/apt/lists/* \
	&& ln -s /usr/share/dotnet/dotnet /usr/bin/dotnet
