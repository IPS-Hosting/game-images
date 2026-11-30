# ipshosting/installer

GitHub: https://github.com/IPS-Hosting/game-images/tree/main/installer

Runs the `steamcmd` and `script` install stages of the game definitions in [games/](../games)
(contract: [cartridge/SPEC.md](../cartridge/SPEC.md) §3.2). The engine starts one short-lived
container per stage with only the data directory of the game server mounted; the game server
container itself never downloads anything.

The image contains:

- steamcmd, bootstrapped at build time, in `$STEAMCMD_DIR` (`/opt/steamcmd`), including
  `linux32/steamclient.so` and `linux64/steamclient.so`
- `steamcmd` on the `PATH`: a wrapper that runs a writable copy of `$STEAMCMD_DIR` (the root
  filesystem is read-only) and retries steamcmd's random exit code 8 ("Missing configuration")
- `curl`, `jq`, `unzip`, `tar`, `gzip`, `xz`, `bzip2`, `procps`
- a non-root user (uid 1000); the engine runs stages with the uid of the game server

Every build gets a CalVer tag (`YYYY.MM.DD[.N]`, never overwritten) besides `v1` and `latest`. The game images
`ipshosting/<short>` of steamcmd games copy steamcmd from this image (`cartridge/image/Dockerfile`).

`cartridge` references it as `DefaultInstallerImage`. After the first published build, that constant is a CalVer tag
pinned by digest (`ipshosting/installer:YYYY.MM.DD@sha256:…`), which Renovate updates: a new build then reaches the
game hosts only with an ipsd release, and the game images only with the pull request that updates the constant. Until
then it is the moving tag `v1`; the build plan of the game images resolves it to its current digest, so all images of
one plan use the same installer and a new installer build rebuilds them.
Builds follow changes of this directory, including Renovate updates of the pinned Debian base image. steamcmd
updates itself at runtime.

## Example

```sh
docker run --rm --read-only --tmpfs /tmp -v "$PWD/server:/home/container" ipshosting/installer:v1 \
  steamcmd +force_install_dir /home/container +login anonymous +app_update 896660 validate +quit
```

## Build

```sh
docker build -t ipshosting/installer:v1 installer/   # or podman build
```
