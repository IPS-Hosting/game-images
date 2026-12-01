# Base of ipshosting/eco (cartridge SPEC §16): ipshosting/steam plus the ASP.NET Core 8 runtime of the server,
# libgdiplus and ICU (globalization of .NET).
FROM docker.io/ipshosting/steam:2026.12.01@sha256:49a61f46ab59ced32f977b0ba59b14c66b649348352fd80cf8ed5b506eea5ec4
COPY --from=mcr.microsoft.com/dotnet/aspnet:8.0.34@sha256:dccacae9e0e103b5d3ba5fbe442dd8d3316b990cd8f2ec9be0a0ec9db0c0e520 /usr/share/dotnet /usr/share/dotnet
ENV DOTNET_ROOT=/usr/share/dotnet
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends libgdiplus libicu76 \
	&& rm -rf /var/lib/apt/lists/* \
	&& ln -s /usr/share/dotnet/dotnet /usr/bin/dotnet
