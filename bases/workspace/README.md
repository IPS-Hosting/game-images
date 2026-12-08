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
- Rust (rustup, pinned stable toolchain, profile minimal with `clippy`, `rustfmt` and `rust-src` for rust-analyzer;
  `RUSTUP_HOME=/usr/local/rustup`, proxies in `/usr/local/cargo/bin`)
- the .NET SDK of the current LTS (10, official release, `/usr/local/dotnet`), telemetry off
- `build-essential` (`gcc`, `g++`, `make`, libc headers) and `pkg-config`, also the linker of Rust and cgo
- Lua 5.4 (`lua5.4`, `liblua5.4-dev`) and `luarocks` (Lua 5.4, installs into `~/.luarocks` by default) for Lua mods
- `shellcheck`, `ripgrep`, `jq`, `less`, `nano`, `vim-tiny`, `procps`, `htop`, `tmux`
- `zip`, `unzip`, `xz-utils`, `tar`, `rsync`, `iproute2`
- the locale `en_US.UTF-8` (`LANG`)
- the static helpers of [tools/](../../tools/): `/usr/local/bin/ips-workspace` (`ips-workspace hold`, the main process)
  and `/usr/local/bin/ips-forward` (`ips-forward tcp <host> <port>`, the relay of SSH port forwards, loopback only)

The platform runs it as the user of the game server, with a read-only root filesystem, no capabilities, a tmp
directory of its own at `/tmp` and `HOME=/home/ips-hosting/.ips-hosting/workspace/home` (created by `ips-workspace hold`
when missing). The toolchains are read-only in the image; everything that users install and every cache goes to HOME,
in the data directory. Login shells (`bash -l`) read `/etc/profile.d/ips-workspace.sh`, which puts the toolchains on
the `PATH` and sets:

| Tool | Setting | In HOME |
| --- | --- | --- |
| npm | `NPM_CONFIG_PREFIX` | `~/.local` (`npm install -g`, executables in `~/.local/bin`) |
| Go | `GOPATH`, `GOMODCACHE`, `GOCACHE` | `~/go` (`go install` into `~/go/bin`), `~/.cache/go-build` |
| Rust | `CARGO_HOME` (`RUSTUP_HOME` stays in the image) | `~/.cargo` (registry, `cargo install` into `~/.cargo/bin`) |
| .NET | `DOTNET_CLI_HOME`, `NUGET_PACKAGES` | `~/.dotnet` (`dotnet tool install -g` into `~/.dotnet/tools`), `~/.nuget/packages` |
| LuaRocks | `/etc/luarocks/config-5.4.lua` | `~/.luarocks` (executables in `~/.luarocks/bin`) |

Python packages go into a virtual environment (`python3 -m venv`). The Rust toolchain cannot change at run time
(`rustup toolchain install` and `rustup component add` need a writable `RUSTUP_HOME`; a user can point `RUSTUP_HOME`
to HOME and install another toolchain there).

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

The versions of Go, rustup, Rust and the .NET SDK are build arguments with their checksums in the `Dockerfile`.
Renovate bumps the versions (pull request "workspace toolchains"); the checksums are updated by hand in that pull
request, and a stale checksum fails the build.
