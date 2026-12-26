# ipshosting/workspace

The workspace container of a game server of [IPS Hosting](https://www.ips-hosting.com/): shells and commands over SSH
and the web terminal, VS Code Remote-SSH and SSH port forwarding. The platform starts it on demand and stops it when it
has been idle. It joins the network and PID namespaces of the pod of the game server
([ipshosting/pause](../pause/README.md)), so it sees the processes and the loopback ports of the game, and mounts the
data directory of the game server at `/home/ips-hosting`.

Debian trixie-slim with:

- `bash`, `git`, `curl`, `ca-certificates`, `openssh-client` (git over SSH from the shell)
- `nodejs`, `npm`, `python3`, `python3-venv`
- Go (official release, `/usr/local/go`), with `go`, `gofmt` and `go vet`
- Rust (standalone installer of the stable release, no rustup, `/usr/local/rust`): `rustc`, `cargo`, the standard
  library, `clippy`, `rustfmt` and `rust-src` for rust-analyzer
- the .NET SDK of the current LTS (10, official release, `/usr/local/dotnet`), telemetry off
- `build-essential` (`gcc`, `g++`, `make`, libc headers) and `pkg-config`, also the linker of Rust and cgo
- Lua 5.4 (`lua5.4`, `liblua5.4-dev`) and `luarocks` (Lua 5.4, installs into `~/.luarocks` by default, `LUA_PATH` and
  `LUA_CPATH` find its modules) for Lua mods
- `shellcheck`, `ripgrep`, `jq`, `less`, `nano`, `vim-tiny`, `procps`, `htop`, `tmux`
- `zip`, `unzip`, `xz-utils`, `tar`, `rsync`, `iproute2`
- the locale `en_US.UTF-8` (`LANG`)
- [`ips`](../../tools/cmd/ips/main.go), which controls the game server: `ips status`, `start`, `stop`, `restart`,
  `send`, `console` and `logs` (`ips help`). It talks to the platform over the socket `/run/ips/ips.sock` with the token
  of the session in `IPS_WORKSPACE_TOKEN`; without them it exits with 3
- the static helpers of [tools/](../../tools/): `/usr/local/bin/ips-workspace` (`ips-workspace hold`, the main process)
  and `/usr/local/bin/ips-forward` (`ips-forward tcp <host> <port>`, the relay of SSH port forwards, loopback only)

The platform runs it as the user of the game server, with a read-only root filesystem, no capabilities, a tmp
directory of its own at `/tmp` and `HOME=/home/ips-workspace` (a directory of the game server outside of its files;
`ips-workspace hold` creates HOME when missing). The toolchains are read-only in the image; everything that users
install and every cache goes to HOME. The image `ENV` sets the following for `HOME=/home/ips-workspace`, so every
process sees it, also the VS Code server and its tasks, which are no login shell. Login shells (`bash -l`) read
`/etc/profile.d/ips-workspace.sh`, which sets the same derived from `$HOME` again, because `/etc/profile` resets `PATH`:

| Tool | Setting | In HOME |
| --- | --- | --- |
| npm | `NPM_CONFIG_PREFIX` | `~/.npm-global` (`npm install -g`, executables in `~/.npm-global/bin`) |
| Go | `GOPATH`, `GOMODCACHE`, `GOCACHE` | `~/go` (`go install` into `~/go/bin`), `~/.cache/go-build` |
| Rust | `CARGO_HOME` | `~/.cargo` (registry, `cargo install` into `~/.cargo/bin`) |
| .NET | `DOTNET_CLI_HOME`, `NUGET_PACKAGES` | `~/.dotnet` (`dotnet tool install -g` into `~/.dotnet/tools`), `~/.nuget/packages` |
| LuaRocks | `/etc/luarocks/config-5.4.lua`, `LUA_PATH`, `LUA_CPATH` | `~/.luarocks` (executables in `~/.luarocks/bin`) |

`~/.local/bin` is on the `PATH` too (pip `--user`, own scripts). Python packages go into a virtual environment
(`python3 -m venv`). There is one Rust toolchain and no rustup: `rust-toolchain.toml` files are not followed (a user
who needs another toolchain can install rustup into HOME).

Every interactive bash has colours: login shells (web terminal and SSH, `bash -l`) and non-login ones (VS Code
terminal). `/etc/bash.bashrc` (also read by login shells through `/etc/profile`) sources
`/etc/ips-workspace/bashrc.sh`: `LS_COLORS` (`dircolors`, from `~/.dircolors` when present), the aliases `ls`, `grep`,
`egrep`, `fgrep`, `diff` and `ip` with `--color=auto`, a colour prompt `user@host:cwd$` and `LESS=-R` (less shows
coloured output and the ANSI logs). The files of the user in HOME (`~/.bashrc`, `~/.bash_profile`, `~/.profile`) run
afterwards and win; the image never creates them. Non-interactive shells (`bash -lc`, the VS Code server) get none of
it. git keeps its default pager flags through `core.pager = less -FRX` in `/etc/gitconfig`.

The image user is `nobody` (65534) and the command `ips-workspace hold`. Like the game images, it is built for
`linux/amd64` only. Every build gets a CalVer tag (`YYYY.MM.DD[.N]`, never overwritten) and moves `latest`; the
platform pins a CalVer tag with its digest.

## Build

From the repository root, with the Go module `tools/` as the named build context `tools`:

```sh
docker build --build-context tools=tools -t ipshosting/workspace:dev bases/workspace/   # or podman build
docker run --rm --memory 2g --cpus 2 --pids-limit 1024 --read-only --tmpfs /tmp:exec --user 4711:4711 \
  -v "$PWD/bases/workspace/check.sh:/check.sh:ro" ipshosting/workspace:dev sh /check.sh
```

The check builds a Go, Rust (`rustc` and an offline `cargo build`), C and .NET console program in HOME without
network access to module proxies, crates.io or NuGet. With a `noexec` `/tmp` (plain `--tmpfs /tmp` of docker) it
builds them without running the native ones.

The versions of Go, Rust and the .NET SDK are build arguments in the `Dockerfile`, each with the checksums of every
file that the build downloads (`GO_SHA256`; `RUST_SHA256` and `RUST_SRC_SHA256`; `DOTNET_SHA512`); nothing is
fetched without a pinned checksum. Renovate bumps only the versions (pull request "workspace toolchains"): **a
version bump needs the new checksums**, added by hand in that pull request from the sources listed in the
`Dockerfile`. Until then the build fails at the checksum.
