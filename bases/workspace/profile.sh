# shellcheck shell=sh
# /etc/profile.d/ips-workspace.sh of ipshosting/workspace, read by login shells (ipsd runs bash -l and bash -lc). The
# root filesystem is read-only: the toolchains in /usr/local are read-only, and everything that users install and every
# cache goes to HOME, whose executables are on the PATH. The image ENV sets the same for HOME=/home/ips-workspace (for
# processes that are no login shell); this file derives it from $HOME, because /etc/profile resets PATH.

if [ -n "${HOME:-}" ] && [ "$HOME" != / ]; then
	# npm: global packages (npm install -g).
	NPM_CONFIG_PREFIX="$HOME/.npm-global"
	# Go: modules, go install and the build cache.
	GOPATH="$HOME/go"
	GOMODCACHE="$HOME/go/pkg/mod"
	GOCACHE="$HOME/.cache/go-build"
	# Rust: registry, git checkouts and cargo install (the toolchain is in /usr/local/rust).
	CARGO_HOME="$HOME/.cargo"
	# .NET: first-run files, NuGet packages and dotnet tool install -g.
	DOTNET_CLI_HOME="$HOME"
	NUGET_PACKAGES="$HOME/.nuget/packages"
	# Lua 5.4: modules of LuaRocks (~/.luarocks), then the default paths (;;).
	LUA_PATH="$HOME/.luarocks/share/lua/5.4/?.lua;$HOME/.luarocks/share/lua/5.4/?/init.lua;;"
	LUA_CPATH="$HOME/.luarocks/lib/lua/5.4/?.so;;"
	export NPM_CONFIG_PREFIX GOPATH GOMODCACHE GOCACHE CARGO_HOME DOTNET_CLI_HOME NUGET_PACKAGES LUA_PATH LUA_CPATH
fi

# PATH in the order of the image ENV: the bin directories in HOME first, then the toolchains.
for dir in /usr/local/dotnet /usr/local/rust/bin /usr/local/go/bin; do
	case ":$PATH:" in
	*":$dir:"*) ;;
	*) PATH="$dir:$PATH" ;;
	esac
done
if [ -n "${HOME:-}" ] && [ "$HOME" != / ]; then
	for dir in "$HOME/.luarocks/bin" "$HOME/.dotnet/tools" "$HOME/.cargo/bin" "$HOME/go/bin" "$HOME/.local/bin" \
		"$HOME/.npm-global/bin"; do
		case ":$PATH:" in
		*":$dir:"*) ;;
		*) PATH="$dir:$PATH" ;;
		esac
	done
fi
unset dir
DOTNET_ROOT=/usr/local/dotnet
DOTNET_CLI_TELEMETRY_OPTOUT=1
DOTNET_NOLOGO=1
DOTNET_GENERATE_ASPNET_CERTIFICATE=false
export PATH DOTNET_ROOT DOTNET_CLI_TELEMETRY_OPTOUT DOTNET_NOLOGO DOTNET_GENERATE_ASPNET_CERTIFICATE
