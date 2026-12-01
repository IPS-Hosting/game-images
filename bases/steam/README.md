# ipshosting/steam

The base image of the game images `ipshosting/<short>` of Linux dedicated servers that are installed with steamcmd
(see [cartridge/SPEC.md](../../cartridge/SPEC.md) §16). Debian trixie-slim with:

- the tools of script stages: `curl`, `jq`, `unzip`, `tar`, `gzip`, `xz`, `bzip2`, `procps`
- the 32-bit runtime of steamcmd and Steam client libraries: `lib32gcc-s1`, `lib32stdc++6`, i386 enabled with
  `libc6:i386` and `libstdc++6:i386`
- libraries many servers load: SDL2, libcurl (OpenSSL and GnuTLS), OpenSSL, zlib, libatomic, fontconfig
- `tzdata`, the locale `en_US.UTF-8` (`LANG`), `iproute2` and `net-tools`

steamcmd is not part of it: the game images copy it from [ipshosting/installer](../../installer/README.md). The image has
no user, `HOME`, working directory or entrypoint: the platform and `cartridge run` set them. It works on a read-only
root filesystem. Like the game images, it is built for `linux/amd64` only.

A game that needs more packages has a small `games/<short>/Dockerfile`:

```dockerfile
FROM docker.io/ipshosting/steam:YYYY.MM.DD@sha256:…
RUN apt-get update && apt-get install -y --no-install-recommends gdb && rm -rf /var/lib/apt/lists/*
```

A game without extra packages uses the image directly as `build.base`. Every build gets a CalVer tag
(`YYYY.MM.DD[.N]`, never overwritten) and moves `latest`. Definitions and Dockerfiles pin a CalVer tag with its digest,
and Renovate updates the pins.

## Build

```sh
docker build -t ipshosting/steam:dev bases/steam/   # or podman build
```
