# ipshosting/workspace

The workspace container of a game server of [IPS Hosting](https://www.ips-hosting.com/): shells and commands over SSH
and the web terminal, VS Code Remote-SSH and SSH port forwarding. The platform starts it on demand and stops it when it
has been idle. It joins the network and PID namespaces of the pod of the game server
([ipshosting/pause](../pause/README.md)), so it sees the processes and the loopback ports of the game, and mounts the
data directory of the game server at `/home/ips-hosting`.

Debian trixie-slim with:

- `bash`, `git`, `curl`, `ca-certificates`, `openssh-client` (git over SSH from the shell)
- `nodejs`, `npm`, `python3`, `python3-venv`
- `ripgrep`, `jq`, `less`, `nano`, `vim-tiny`, `procps`, `htop`, `tmux`
- `zip`, `unzip`, `xz-utils`, `tar`, `rsync`, `iproute2`
- the locale `en_US.UTF-8` (`LANG`)
- the static helpers of [tools/](../../tools/): `/usr/local/bin/ips-workspace` (`ips-workspace hold`, the main process)
  and `/usr/local/bin/ips-forward` (`ips-forward tcp <host> <port>`, the relay of SSH port forwards, loopback only)

The platform runs it as the user of the game server, with a read-only root filesystem, no capabilities, a tmp
directory of its own at `/tmp` and `HOME=/home/ips-hosting/.ips-hosting/workspace/home` (created by `ips-workspace hold`
when missing). Login shells (`bash -l`) read `/etc/profile.d/ips-workspace.sh`, which points the npm prefix to
`$HOME/.local` and puts `$HOME/.local/bin` on the `PATH`, so tools that users install end up in the data directory.
Python packages go into a virtual environment (`python3 -m venv`).

The image user is `nobody` (65534) and the command `ips-workspace hold`. Like the game images, it is built for
`linux/amd64` only. Every build gets a CalVer tag (`YYYY.MM.DD[.N]`, never overwritten) and moves `latest`; the
platform pins a CalVer tag with its digest.

## Build

From the repository root, with the Go module `tools/` as the named build context `tools`:

```sh
docker build --build-context tools=tools -t ipshosting/workspace:dev bases/workspace/   # or podman build
docker run --rm --read-only --tmpfs /tmp --user 4711:4711 -v "$PWD/bases/workspace/check.sh:/check.sh:ro" \
  ipshosting/workspace:dev sh /check.sh
```
