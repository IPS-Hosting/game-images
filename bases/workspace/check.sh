#!/bin/sh
# Contract of ipshosting/workspace, run by the bases workflow inside the built image (read-only root, arbitrary user).
# It needs a writable /tmp, as ipsd mounts one: podman --read-only mounts a tmpfs there, docker needs --tmpfs /tmp. The
# toolchain checks are offline-safe (no crates.io, NuGet or module proxy).
set -eu

for tool in bash git curl ssh node npm python3 rg jq less nano vi ps htop tmux zip unzip xz tar rsync ip locale \
	gcc g++ make pkg-config shellcheck lua5.4 luarocks; do
	command -v "$tool" >/dev/null || {
		echo "missing: $tool" >&2
		exit 1
	}
done
test -x /usr/local/bin/ips-workspace
test -x /usr/local/bin/ips-forward
test -x /usr/local/bin/ips
locale -a | grep -qix en_US.utf8
test "$LANG" = en_US.UTF-8
git --version
echo "node $(node --version), $(python3 --version), $(lua5.4 -v), $(gcc --version | head -n 1)"

# Processes that are no login shell (VS Code server, its tasks) get the environment of the image for the HOME of ipsd.
test "$HOME" = /home/ips-workspace
test "$(sh -c 'echo "$NPM_CONFIG_PREFIX"')" = /home/ips-workspace/.npm-global
test "$(sh -c 'echo "$CARGO_HOME"')" = /home/ips-workspace/.cargo
test "$(sh -c 'echo "$GOPATH"')" = /home/ips-workspace/go
test "$(sh -c 'echo "$NUGET_PACKAGES"')" = /home/ips-workspace/.nuget/packages
test "$(sh -c 'echo "$LUA_PATH"')" = "/home/ips-workspace/.luarocks/share/lua/5.4/?.lua;/home/ips-workspace/.luarocks/share/lua/5.4/?/init.lua;;"
test "$(sh -c 'echo "$LUA_CPATH"')" = "/home/ips-workspace/.luarocks/lib/lua/5.4/?.so;;"
for dir in .npm-global/bin .local/bin go/bin .cargo/bin .dotnet/tools .luarocks/bin; do
	sh -c 'case ":$PATH:" in *":/home/ips-workspace/'"$dir"':"*) ;; *) exit 1 ;; esac' || {
		echo "missing on the PATH of non-login processes: /home/ips-workspace/$dir" >&2
		exit 1
	}
done
for tool in go rustc cargo dotnet lua5.4; do
	sh -c "command -v $tool" >/dev/null
done

# HOME in a writable directory (ipsd mounts one at /home/ips-workspace); login shells derive everything from it.
HOME=$(mktemp -d)/home
export HOME
mkdir "$HOME"
bash -lc true
test "$(bash -lc 'npm config get prefix')" = "$HOME/.npm-global"
bash -lc 'case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) exit 1 ;; esac'
# No entry twice on the PATH of login shells.
test "$(bash -lc 'printf "%s\n" "$PATH" | tr : "\n" | sort | uniq -d')" = ""
git config --global user.name workspace-check
test -f "$HOME/.gitconfig"
python3 -m venv "$HOME/venv"
"$HOME/venv/bin/python" -m pip --version >/dev/null

# The toolchains as login shells see them: on the PATH, caches in HOME, nothing written to the root filesystem.
for tool in go gofmt rustc cargo cargo-clippy clippy-driver rustfmt dotnet; do
	bash -lc "command -v $tool" >/dev/null || {
		echo "missing in login shells: $tool" >&2
		exit 1
	}
done
test "$(bash -lc 'go env GOPATH')" = "$HOME/go"
test "$(bash -lc 'go env GOCACHE')" = "$HOME/.cache/go-build"
test "$(bash -lc 'echo "$CARGO_HOME"')" = "$HOME/.cargo"
test "$(bash -lc 'echo "$NUGET_PACKAGES"')" = "$HOME/.nuget/packages"
test "$(bash -lc 'echo "$DOTNET_CLI_TELEMETRY_OPTOUT"')" = 1
for dir in .npm-global/bin go/bin .cargo/bin .dotnet/tools .luarocks/bin; do
	bash -lc 'case ":$PATH:" in *":$HOME/'"$dir"':"*) ;; *) exit 1 ;; esac'
done
# Built programs run only where the file system allows it (docker --tmpfs /tmp is noexec unless :exec is given).
exec_ok=false
printf '#!/bin/sh\n' >"$HOME/exec-probe"
chmod +x "$HOME/exec-probe"
if "$HOME/exec-probe" 2>/dev/null; then exec_ok=true; else echo "noexec HOME: built programs are not run"; fi

mkdir "$HOME/hello"
cat >"$HOME/hello/main.go" <<'EOF'
package main

import "fmt"

func main() { fmt.Println("hello go") }
EOF
bash -lc 'cd "$HOME/hello" && go version && go mod init example.com/hello 2>/dev/null && go vet . && go build -o hello-go .'
test -d "$HOME/.cache/go-build"
if $exec_ok; then test "$("$HOME/hello/hello-go")" = "hello go"; fi

cat >"$HOME/hello/main.rs" <<'EOF'
fn main() {
    println!("hello rust");
}
EOF
bash -lc 'rustc --version && cargo --version && cargo clippy --version && rustfmt --check "$HOME/hello/main.rs" && rustc -O -o "$HOME/hello/hello-rs" "$HOME/hello/main.rs"'
if $exec_ok; then test "$("$HOME/hello/hello-rs")" = "hello rust"; fi
# rust-src is in the sysroot, where rust-analyzer looks for the sources of the standard library.
test -f "$(rustc --print sysroot)/lib/rustlib/src/rust/library/std/src/lib.rs"
# A cargo project without dependencies builds offline; the target directory and CARGO_HOME are in HOME.
bash -lc 'cd "$HOME" && cargo new --quiet --vcs none hello-cargo && cd hello-cargo && cargo build --quiet --offline'
test -f "$HOME/hello-cargo/target/debug/hello-cargo"

cat >"$HOME/hello/hello-c.c" <<'EOF'
#include <stdio.h>
int main(void) { puts("hello c"); return 0; }
EOF
make -s -C "$HOME/hello" hello-c
if $exec_ok; then test "$("$HOME/hello/hello-c")" = "hello c"; fi

# .NET: the SDK runs, and a console project restores and builds from the packs of the SDK (no NuGet packages). The
# app runs through the dotnet host of the image (no apphost), so it runs on a noexec HOME too.
bash -lc 'dotnet --info >/dev/null && dotnet --list-sdks'
bash -lc 'cd "$HOME" && dotnet new console --output hello-dotnet >/dev/null && cd hello-dotnet && dotnet build --nologo --verbosity quiet -p:UseAppHost=false'
test "$(bash -lc 'dotnet "$HOME"/hello-dotnet/bin/Debug/*/hello-dotnet.dll')" = "Hello, World!"
test -d "$HOME/.dotnet"

lua5.4 -e 'assert(_VERSION == "Lua 5.4")'
test "$(bash -lc 'luarocks config lua_version')" = 5.4
test "$(bash -lc 'luarocks config local_by_default')" = true
# Modules in the LuaRocks tree of HOME can be required (LUA_PATH), without installing anything.
mkdir -p "$HOME/.luarocks/share/lua/5.4/ipscheck"
printf 'return "lua module ok"\n' >"$HOME/.luarocks/share/lua/5.4/ipscheck_mod.lua"
printf 'return "lua package ok"\n' >"$HOME/.luarocks/share/lua/5.4/ipscheck/init.lua"
test "$(bash -lc 'lua5.4 -e "print((require(\"ipscheck_mod\")))"')" = "lua module ok"
test "$(bash -lc 'lua5.4 -e "print((require(\"ipscheck\")))"')" = "lua package ok"
test "$(bash -lc 'lua5.4 -e "print(require(\"string\") == string)"')" = true
printf '#!/bin/sh\necho ok\n' >"$HOME/hello/ok.sh"
shellcheck "$HOME/hello/ok.sh"

# Colours in interactive shells (/etc/ips-workspace/bashrc.sh from /etc/bash.bashrc), login (web terminal, SSH) and
# non-login (VS Code terminal); bash -i without a terminal complains about job control on stderr. ipsd sets TERM.
TERM=xterm-256color
export TERM
for flags in -ic -lic; do
	test "$(bash "$flags" 'alias ls' 2>/dev/null)" = "alias ls='ls --color=auto'"
	for cmd in grep egrep fgrep diff ip; do
		test "$(bash "$flags" "alias $cmd" 2>/dev/null)" = "alias $cmd='$cmd --color=auto'"
	done
	test "$(bash "$flags" 'echo "$LESS"' 2>/dev/null)" = -R
	test -n "$(bash "$flags" 'echo "$LS_COLORS"' 2>/dev/null)"
	bash "$flags" 'echo "$PS1"' 2>/dev/null | grep -qF '\[\e[1;32m\]\u@\h'
	# Sourcing /etc/bash.bashrc again does not define anything twice or fail.
	test "$(bash "$flags" '. /etc/bash.bashrc; alias ls' 2>/dev/null)" = "alias ls='ls --color=auto'"
done
test "$(TERM=dumb bash -ic 'echo "$PS1"' 2>/dev/null)" = '\u@\h:\w\$ '
test "$(LESS=-X bash -lic 'echo "$LESS"' 2>/dev/null)" = -X
test "$(git config --system core.pager)" = 'less -FRX'
# Non-interactive shells (bash -lc of ipsd, the VS Code server) get no aliases, no LESS and print nothing.
test "$(bash -lc true 2>&1)" = ""
test "$(bash -c true 2>&1)" = ""
test "$(bash -lc 'alias')" = ""
test "$(bash -lc 'echo "${LESS-unset}"')" = unset
# The files of the user in HOME run after the system files and win.
printf "PS1='mine> '\nalias ls='ls -F'\n" >"$HOME/.bashrc"
# shellcheck disable=SC2016 # expanded by bash -l
printf '. "$HOME/.bashrc"\n' >"$HOME/.bash_profile"
for flags in -ic -lic; do
	test "$(bash "$flags" 'echo "$PS1"' 2>/dev/null)" = 'mine> '
	test "$(bash "$flags" 'alias ls' 2>/dev/null)" = "alias ls='ls -F'"
	test "$(bash "$flags" 'alias grep' 2>/dev/null)" = "alias grep='grep --color=auto'"
done
rm "$HOME/.bashrc" "$HOME/.bash_profile"

# ips knows its help; without the socket of the platform it exits with 3.
ips help | grep -q 'ips restart'
code=0
ips status 2>/dev/null || code=$?
test "$code" = 3

# A tmux session takes the token of ips from its client, not from the user who started the server.
IPS_WORKSPACE_TOKEN=first tmux new-session -d -s first
IPS_WORKSPACE_TOKEN=second tmux new-session -d -s second
test "$(tmux show-environment -t second IPS_WORKSPACE_TOKEN)" = IPS_WORKSPACE_TOKEN=second
tmux kill-server

# ips-forward relays to the loopback address and refuses other hosts (exit code 2).
code=0
ips-forward tcp 10.0.0.1 22 </dev/null 2>/dev/null || code=$?
test "$code" = 2
python3 - "$HOME/port" <<'EOF' &
import os, socket, sys
server = socket.socket()
server.bind(("127.0.0.1", 0))
server.listen(1)
with open(sys.argv[1] + ".tmp", "w") as f:
    f.write(str(server.getsockname()[1]))
os.rename(sys.argv[1] + ".tmp", sys.argv[1])
conn, _ = server.accept()
data = b""
while chunk := conn.recv(4096):
    data += chunk
conn.sendall(data.upper())
conn.close()
EOF
server=$!
i=0
while [ ! -f "$HOME/port" ] && [ "$i" -lt 50 ]; do
	sleep 0.1
	i=$((i + 1))
done
test "$(printf ping | ips-forward tcp 127.0.0.1 "$(cat "$HOME/port")")" = PING
wait "$server"

# ips-workspace hold creates HOME and exits with 0 on SIGTERM.
HOME="$HOME/hold" ips-workspace hold &
hold=$!
sleep 1
test -d "$HOME/hold"
kill -TERM "$hold"
wait "$hold"
echo "ipshosting/workspace: contract ok"
