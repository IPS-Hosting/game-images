# ipshosting/workspace: the on-demand workspace container of a game server on the platform (ipsd): shells and commands
# over SSH and the web terminal, VS Code Remote-SSH and port forwarding. It joins the network and PID namespaces of the
# pod (ipshosting/pause) and mounts the data directory of the game server like the game container.
#
# ipsd runs it as the user of the game server with a read-only root filesystem, HOME in the data directory
# (/home/ips-hosting/.ips-hosting/workspace/home) and a tmp directory of its own at /tmp. Tools that users install go to
# HOME (npm prefix, GOPATH, CARGO_HOME, NuGet, LuaRocks and PATH: /etc/profile.d/ips-workspace.sh, read by the login
# shells of ipsd). The toolchains (Go, Rust, .NET) are read-only in the image under /usr/local; their caches live in HOME.
#
#   docker build --build-context tools=tools -t ipshosting/workspace:dev bases/workspace/   (from the repository root; or podman build)
FROM docker.io/library/golang:1.26-trixie@sha256:f9e99477a80ccd7adfb69780510b22c7249ce9169885f18aa762cd886e75e018 AS build
WORKDIR /src
COPY --from=tools . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/ips-workspace ./cmd/ips-forward

# The toolchains, downloaded and verified against pinned checksums. Renovate bumps the versions (comments
# "renovate:", one pull request "workspace toolchains"); the checksums of a new version are updated by hand in that
# pull request (Go: go.dev/dl, rustup: rustup-init.sha256, .NET: releases.json), a stale one fails the build.
FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS toolchains

# renovate: datasource=golang-version depName=go-workspace packageName=go
ARG GO_VERSION=1.27.4
ARG GO_SHA256=7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840
# renovate: datasource=github-tags depName=rust-lang/rustup
ARG RUSTUP_VERSION=1.29.3
ARG RUSTUP_SHA256=b1c8cb14e30889e7e2999e6b69e62d9e9b9ffc0f4df8180564d306d9680e6c55
# renovate: datasource=github-releases depName=rust-lang/rust
ARG RUST_VERSION=1.100.1
# The .NET LTS (10): Renovate proposes its patches only (renovate.json), the next LTS is a manual change.
# renovate: datasource=dotnet-version depName=dotnet-sdk
ARG DOTNET_VERSION=10.0.404
ARG DOTNET_SHA512=577d0eb17fec33d029104c5c63a1ab0accc3e28776274abef2218dbac5af18d2109b5406d26b31d76f5c245215e3ba0926a94c20246c672c41847c9e1eb1dc50

SHELL ["/bin/sh", "-eux", "-c"]
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends ca-certificates curl \
	&& rm -rf /var/lib/apt/lists/*

WORKDIR /download

RUN curl -fsSLo go.tar.gz "https://dl.google.com/go/go${GO_VERSION}.linux-amd64.tar.gz" \
	&& echo "${GO_SHA256}  go.tar.gz" | sha256sum -c - \
	&& tar -C /usr/local -xzf go.tar.gz \
	&& rm -rf /usr/local/go/test /usr/local/go/api /usr/local/go/doc go.tar.gz \
	&& /usr/local/go/bin/go version

# System-wide under /usr/local, read-only at run time: rustc, cargo, clippy, rustfmt and rust-src (for rust-analyzer).
# The image sets RUSTUP_HOME only; CARGO_HOME (registry, git checkouts, cargo install) defaults to $HOME/.cargo.
ENV RUSTUP_HOME=/usr/local/rustup CARGO_HOME=/usr/local/cargo
RUN curl -fsSLo rustup-init "https://static.rust-lang.org/rustup/archive/${RUSTUP_VERSION}/x86_64-unknown-linux-gnu/rustup-init" \
	&& echo "${RUSTUP_SHA256}  rustup-init" | sha256sum -c - \
	&& chmod +x rustup-init \
	&& ./rustup-init -y --no-modify-path --profile minimal \
		--default-toolchain "${RUST_VERSION}" --component clippy,rustfmt,rust-src \
	&& rm -rf rustup-init "$RUSTUP_HOME/downloads" "$RUSTUP_HOME/tmp" "$RUSTUP_HOME"/toolchains/*/share/doc \
		"$CARGO_HOME/registry" "$CARGO_HOME/env" "$CARGO_HOME/env.fish" "$CARGO_HOME/env.nu" \
	&& "$CARGO_HOME/bin/rustc" --version && "$CARGO_HOME/bin/cargo" --version

RUN curl -fsSLo dotnet.tar.gz "https://builds.dotnet.microsoft.com/dotnet/Sdk/${DOTNET_VERSION}/dotnet-sdk-${DOTNET_VERSION}-linux-x64.tar.gz" \
	&& echo "${DOTNET_SHA512}  dotnet.tar.gz" | sha512sum -c - \
	&& mkdir /usr/local/dotnet \
	&& tar -C /usr/local/dotnet -xzf dotnet.tar.gz \
	&& rm dotnet.tar.gz

FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

ENV LANG=en_US.UTF-8

# No documentation (dpkg excludes), as in debian:*-slim; the C/C++ toolchain is also the linker of Rust and of cgo.
# libicu76 is the globalization library of .NET. LuaRocks uses Lua 5.4 and installs into $HOME/.luarocks (the root
# filesystem is read-only).
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends \
		bash ca-certificates curl git openssh-client \
		nodejs npm python3 python3-venv \
		build-essential pkg-config \
		lua5.4 liblua5.4-dev luarocks \
		libicu76 \
		ripgrep jq less nano vim-tiny procps htop tmux shellcheck \
		zip unzip xz-utils tar rsync iproute2 locales \
	&& sed -i 's/^# *en_US.UTF-8 UTF-8/en_US.UTF-8 UTF-8/' /etc/locale.gen \
	&& locale-gen \
	&& printf 'return "5.4"\n' >/etc/luarocks/default-lua-version.lua \
	&& printf 'local_by_default = true\n' >>/etc/luarocks/config-5.4.lua \
	&& rm -rf /var/lib/apt/lists/* /var/cache/apt/* /var/log/apt/* /var/log/dpkg.log /tmp/* /var/tmp/*

COPY --from=toolchains /usr/local/go /usr/local/go
COPY --from=toolchains /usr/local/rustup /usr/local/rustup
COPY --from=toolchains /usr/local/cargo /usr/local/cargo
COPY --from=toolchains /usr/local/dotnet /usr/local/dotnet

# Toolchain settings that do not depend on HOME; login shells (/etc/profile resets PATH) get PATH from profile.sh.
ENV PATH=/usr/local/go/bin:/usr/local/cargo/bin:/usr/local/dotnet:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
	RUSTUP_HOME=/usr/local/rustup \
	DOTNET_ROOT=/usr/local/dotnet \
	DOTNET_CLI_TELEMETRY_OPTOUT=1 \
	DOTNET_NOLOGO=1 \
	DOTNET_GENERATE_ASPNET_CERTIFICATE=false

COPY profile.sh /etc/profile.d/ips-workspace.sh
COPY --from=build /out/ips-workspace /out/ips-forward /usr/local/bin/

USER 65534:65534
CMD ["/usr/local/bin/ips-workspace", "hold"]
