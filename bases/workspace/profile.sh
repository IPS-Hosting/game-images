# shellcheck shell=sh
# /etc/profile.d/ips-workspace.sh of ipshosting/workspace, read by login shells (ipsd runs bash -l and bash -lc). The
# root filesystem is read-only: the toolchains in /usr/local are read-only, and everything that users install and every
# cache goes to HOME, whose executables are on the PATH.

# /etc/profile resets PATH: the toolchains of the image (also set by the image ENV for other processes).
for dir in /usr/local/dotnet /usr/local/cargo/bin /usr/local/go/bin; do
	case ":$PATH:" in
	*":$dir:"*) ;;
	*) PATH="$dir:$PATH" ;;
	esac
done
unset dir
RUSTUP_HOME=/usr/local/rustup
DOTNET_ROOT=/usr/local/dotnet
DOTNET_CLI_TELEMETRY_OPTOUT=1
DOTNET_NOLOGO=1
DOTNET_GENERATE_ASPNET_CERTIFICATE=false
export PATH RUSTUP_HOME DOTNET_ROOT DOTNET_CLI_TELEMETRY_OPTOUT DOTNET_NOLOGO DOTNET_GENERATE_ASPNET_CERTIFICATE

if [ -n "${HOME:-}" ] && [ "$HOME" != / ]; then
	# npm: global packages (npm install -g).
	NPM_CONFIG_PREFIX="$HOME/.local"
	# Go: modules, go install and the build cache.
	GOPATH="$HOME/go"
	GOMODCACHE="$HOME/go/pkg/mod"
	GOCACHE="$HOME/.cache/go-build"
	# Rust: registry, git checkouts and cargo install (the toolchain stays in RUSTUP_HOME).
	CARGO_HOME="$HOME/.cargo"
	# .NET: first-run files, NuGet packages and dotnet tool install -g.
	DOTNET_CLI_HOME="$HOME"
	NUGET_PACKAGES="$HOME/.nuget/packages"
	export NPM_CONFIG_PREFIX GOPATH GOMODCACHE GOCACHE CARGO_HOME DOTNET_CLI_HOME NUGET_PACKAGES
	for dir in "$HOME/.luarocks/bin" "$HOME/.dotnet/tools" "$CARGO_HOME/bin" "$GOPATH/bin" "$HOME/.local/bin"; do
		case ":$PATH:" in
		*":$dir:"*) ;;
		*) PATH="$dir:$PATH" ;;
		esac
	done
	unset dir
	export PATH
fi
