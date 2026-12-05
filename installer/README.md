# ipshosting/installer

GitHub: https://github.com/IPS-Hosting/game-images/tree/main/installer

Runs the `steamcmd` and `script` install stages of the game definitions in [games/](../games)
(contract: [cartridge/SPEC.md](../cartridge/SPEC.md) §8). ipsd starts one short-lived
container per stage with only the data directory of the game server mounted; the game server
container itself never downloads anything.

The image contains:

- steamcmd, bootstrapped at build time, in `$STEAMCMD_DIR` (`/opt/steamcmd`), including
  `linux32/steamclient.so` and `linux64/steamclient.so`
- `steamcmd` on the `PATH`: a wrapper that runs a writable copy of `$STEAMCMD_DIR` (the root
  filesystem is read-only), warms a fresh copy up with one anonymous login, retries steamcmd's random
  exit code 8 ("Missing configuration", state 0x202) up to four times with a growing pause and, when
  Steam no longer serves the depot manifest of the installed build (state 0x6, "Access Denied" in the
  content log, read from `$HOME/Steam/logs` and `logs/` of steamcmd), runs once more without the app
  manifest; steamcmd then installs the current build again (Palworld: the full 4.9 GB)
- `curl`, `jq`, `unzip`, `tar`, `gzip`, `xz`, `bzip2`, `procps`
- a non-root user (uid 1000); ipsd runs stages with the uid of the game server

Every build gets a CalVer tag (`YYYY.MM.DD[.N]`, never overwritten) and moves `latest`. The game images
`ipshosting/<short>` of steamcmd games copy steamcmd from this image (`cartridge/image/Dockerfile`).

`cartridge` references it as `DefaultInstallerImage`: a CalVer tag pinned by digest
(`ipshosting/installer:YYYY.MM.DD@sha256:…`), which Renovate updates. A new build therefore reaches the game hosts only
with an ipsd release, and the game images only with the pull request that updates the constant.
Builds follow changes of this directory, including Renovate updates of the pinned Debian base image. steamcmd
updates itself at runtime.

## Example

```sh
docker run --rm --read-only --tmpfs /tmp -v "$PWD/server:/home/container" ipshosting/installer:latest \
  steamcmd +force_install_dir /home/container +login anonymous +app_update 896660 validate +quit
```

## Build

```sh
docker build -t ipshosting/installer:dev installer/   # or podman build
```
