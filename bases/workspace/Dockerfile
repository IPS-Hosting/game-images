# ipshosting/workspace: the on-demand workspace container of a game server on the platform (ipsd): shells and commands
# over SSH and the web terminal, VS Code Remote-SSH and port forwarding. It joins the network and PID namespaces of the
# pod (ipshosting/pause) and mounts the data directory of the game server like the game container.
#
# ipsd runs it as the user of the game server with a read-only root filesystem, HOME=/home/ips-workspace (a directory of
# the game server outside of its files) and a tmp directory of its own at /tmp. The toolchains (Go, Rust, .NET) are
# read-only in the image under /usr/local; everything that users install and every cache goes to HOME: the image ENV
# sets npm prefix, GOPATH, CARGO_HOME, NuGet, Lua paths and PATH for that HOME (non-login processes such as the VS Code
# server), /etc/profile.d/ips-workspace.sh sets them again for the login shells of ipsd (/etc/profile resets PATH).
#
#   docker build --build-context tools=tools -t ipshosting/workspace:dev bases/workspace/   (from the repository root; or podman build)
FROM docker.io/library/golang:1.27-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c AS build
WORKDIR /src
COPY --from=tools . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/ips ./cmd/ips-workspace ./cmd/ips-forward

# The toolchains, downloaded and verified against pinned checksums. Renovate bumps the versions (comments
# "renovate:", one pull request "workspace toolchains"); the checksums of a new version are updated by hand in that
# pull request, a stale one fails the build:
#   GO_SHA256        https://go.dev/dl/ (sha256 of go<version>.linux-amd64.tar.gz)
#   RUST_SHA256      https://static.rust-lang.org/dist/rust-<version>-x86_64-unknown-linux-gnu.tar.xz.sha256
#   RUST_SRC_SHA256  https://static.rust-lang.org/dist/rust-src-<version>.tar.xz.sha256
#   DOTNET_SHA512    https://builds.dotnet.microsoft.com/dotnet/release-metadata/10.0/releases.json (dotnet-sdk-linux-x64.tar.gz)
FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0 AS toolchains

# renovate: datasource=golang-version depName=go-workspace packageName=go
ARG GO_VERSION=1.27.4
ARG GO_SHA256=7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840
# renovate: datasource=github-releases depName=rust-lang/rust
ARG RUST_VERSION=1.100.1
ARG RUST_SHA256=cf0d1dc00dbccc0bc63ec0bdb3da8bafe3e969cb3fbfa36dc5e6205467a50fea
ARG RUST_SRC_SHA256=7fa2b6310c255785f6567c5745b38a7c75070703f777d0c8c53a867019b31128
# The .NET LTS (10): Renovate proposes its patches only (renovate.json), the next LTS is a manual change.
# renovate: datasource=dotnet-version depName=dotnet-sdk
ARG DOTNET_VERSION=10.0.404
ARG DOTNET_SHA512=577d0eb17fec33d029104c5c63a1ab0accc3e28776274abef2218dbac5af18d2109b5406d26b31d76f5c245215e3ba0926a94c20246c672c41847c9e1eb1dc50

SHELL ["/bin/sh", "-eux", "-c"]
RUN export DEBIAN_FRONTEND=noninteractive \
	&& apt-get update \
	&& apt-get install -y --no-install-recommends ca-certificates curl xz-utils \
	&& rm -rf /var/lib/apt/lists/*

WORKDIR /download

RUN curl -fsSLo go.tar.gz "https://dl.google.com/go/go${GO_VERSION}.linux-amd64.tar.gz" \
	&& echo "${GO_SHA256}  go.tar.gz" | sha256sum -c - \
	&& tar -C /usr/local -xzf go.tar.gz \
	&& rm -rf /usr/local/go/test /usr/local/go/api /usr/local/go/doc go.tar.gz \
	&& /usr/local/go/bin/go version

# The standalone installers of the release (no rustup): every file is verified by the pinned checksums, nothing is
# fetched by a manifest at build time. /usr/local/rust, read-only at run time: rustc, cargo, the standard library,
# clippy, rustfmt and rust-src (for rust-analyzer). CARGO_HOME (registry, git checkouts, cargo install) is in HOME.
RUN curl -fsSLo rust.tar.xz "https://static.rust-lang.org/dist/rust-${RUST_VERSION}-x86_64-unknown-linux-gnu.tar.xz" \
	&& curl -fsSLo rust-src.tar.xz "https://static.rust-lang.org/dist/rust-src-${RUST_VERSION}.tar.xz" \
	&& echo "${RUST_SHA256}  rust.tar.xz" | sha256sum -c - \
	&& echo "${RUST_SRC_SHA256}  rust-src.tar.xz" | sha256sum -c - \
	&& mkdir rust rust-src \
	&& tar -C rust --strip-components=1 -xJf rust.tar.xz \
	&& tar -C rust-src --strip-components=1 -xJf rust-src.tar.xz \
	&& cat rust/components \
	&& ./rust/install.sh --prefix=/usr/local/rust --disable-ldconfig \
		--components=rustc,cargo,rust-std-x86_64-unknown-linux-gnu,clippy-preview,rustfmt-preview \
	&& ./rust-src/install.sh --prefix=/usr/local/rust --disable-ldconfig \
	&& rm -rf rust rust-src rust.tar.xz rust-src.tar.xz /usr/local/rust/share/doc /usr/local/rust/share/man \
	&& /usr/local/rust/bin/rustc --version && /usr/local/rust/bin/cargo --version \
	&& /usr/local/rust/bin/cargo-clippy --version && /usr/local/rust/bin/rustfmt --version

RUN curl -fsSLo dotnet.tar.gz "https://builds.dotnet.microsoft.com/dotnet/Sdk/${DOTNET_VERSION}/dotnet-sdk-${DOTNET_VERSION}-linux-x64.tar.gz" \
	&& echo "${DOTNET_SHA512}  dotnet.tar.gz" | sha512sum -c - \
	&& mkdir /usr/local/dotnet \
	&& tar -C /usr/local/dotnet -xzf dotnet.tar.gz \
	&& rm dotnet.tar.gz

FROM docker.io/library/debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

ENV LANG=en_US.UTF-8

# No documentation (dpkg excludes), as in debian:*-slim; the C/C++ toolchain is also the linker of Rust and of cgo.
# libicu76 is the globalization library of .NET. LuaRocks uses Lua 5.4 and installs into $HOME/.luarocks (the root
# filesystem is read-only); LUA_PATH and LUA_CPATH find its modules.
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
COPY --from=toolchains /usr/local/rust /usr/local/rust
COPY --from=toolchains /usr/local/dotnet /usr/local/dotnet

# The environment of every process, also non-login ones (VS Code server, its tasks and extensions), for the HOME that
# ipsd mounts (workspaceHome). Keep it in sync with profile.sh, which derives the same from $HOME for login shells.
ENV HOME=/home/ips-workspace
ENV PATH=/home/ips-workspace/.npm-global/bin:/home/ips-workspace/.local/bin:/home/ips-workspace/go/bin:/home/ips-workspace/.cargo/bin:/home/ips-workspace/.dotnet/tools:/home/ips-workspace/.luarocks/bin:/usr/local/go/bin:/usr/local/rust/bin:/usr/local/dotnet:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
	NPM_CONFIG_PREFIX=/home/ips-workspace/.npm-global \
	GOPATH=/home/ips-workspace/go \
	GOMODCACHE=/home/ips-workspace/go/pkg/mod \
	GOCACHE=/home/ips-workspace/.cache/go-build \
	CARGO_HOME=/home/ips-workspace/.cargo \
	DOTNET_CLI_HOME=/home/ips-workspace \
	NUGET_PACKAGES=/home/ips-workspace/.nuget/packages \
	LUA_PATH="/home/ips-workspace/.luarocks/share/lua/5.4/?.lua;/home/ips-workspace/.luarocks/share/lua/5.4/?/init.lua;;" \
	LUA_CPATH="/home/ips-workspace/.luarocks/lib/lua/5.4/?.so;;" \
	DOTNET_ROOT=/usr/local/dotnet \
	DOTNET_CLI_TELEMETRY_OPTOUT=1 \
	DOTNET_NOLOGO=1 \
	DOTNET_GENERATE_ASPNET_CERTIFICATE=false

COPY profile.sh /etc/profile.d/ips-workspace.sh
# Colours in every interactive bash (aliases with --color=auto, LS_COLORS, a colour PS1, LESS=-R): /etc/bash.bashrc is
# read by interactive non-login shells and, through /etc/profile, by the login shells of ipsd. git keeps its default
# pager flags (FRX: no pager for output that fits the screen), which it only sets itself when LESS is unset; a
# core.pager of the user (~/.gitconfig) wins.
COPY bashrc.sh /etc/ips-workspace/bashrc.sh
COPY tmux.conf /etc/tmux.conf
RUN printf '\n# ipshosting/workspace: colours (/etc/ips-workspace/bashrc.sh)\n[ -r /etc/ips-workspace/bashrc.sh ] && . /etc/ips-workspace/bashrc.sh\n' >>/etc/bash.bashrc \
	&& git config --system core.pager 'less -FRX'
COPY --from=build /out/ips /out/ips-workspace /out/ips-forward /usr/local/bin/

USER 65534:65534
CMD ["/usr/local/bin/ips-workspace", "hold"]
