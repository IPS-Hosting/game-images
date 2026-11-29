<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Hytale dedicated server

Docker image `ipshosting/hytale`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/hytale/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name hytale \
  -p 5520:5520/udp \
  -p 5523:5523/tcp \
  -v hytale-data:/home/ips-hosting \
  -e OWNER_NAME="..." \
  -e CURSEFORGE_API_KEY=... \
  --stop-timeout 15 \
  ipshosting/hytale
```

`docker stop` stops the server gracefully (the image sends `/stop` to the server console). Follow the log with `docker logs -f hytale`; `docker attach hytale` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  hytale:
    image: ipshosting/hytale
    restart: unless-stopped
    stop_grace_period: 15s
    stdin_open: true
    tty: true
    ports:
      - "5520:5520/udp"
      - "5523:5523/tcp"
    volumes:
      - data:/home/ips-hosting
    environment:
      OWNER_NAME: "..."
      CURSEFORGE_API_KEY: "..."
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `PATCHLINE` | `release` | Patchline: `release`, `pre-release` |
| `OWNER_NAME` |  | Owner name |
| `OWNER_UUID` |  | Owner UUID |
| `ALLOW_OP` | `0` | Allow OP: `1` or `0` |
| `BACKUP` | `0` | Automatic backups: `1` or `0` |
| `BACKUP_DIR` |  | Backup directory |
| `BACKUP_FREQUENCY` |  | Backup interval (minutes) (1–) |
| `BACKUP_MAX_COUNT` |  | Maximum number of backups (1–) |
| `CF_MODS` | `["1430881","1430875"]` | CurseForge mods (JSON list, e.g. ["a","b"]) |
| `QUERY_PASSWORD` | *generated* | Query password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 5520 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 5523 | TCP | `CARTRIDGE_PORT_WEB` | web |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=5620 -p 5620:5620/udp`).

## Good to know

- The game is installed on the first start and again after an update of the image. `CARTRIDGE_UPDATE=true` reinstalls it on every start.
- Mods from CurseForge: list the mod ids in `CF_MODS` (JSON array, e.g. `["123456", "234567:5012345"]`); `<modId>:<fileId>` pins a file, otherwise every start installs the newest version together with its required dependencies into `mods/`. This needs your own CurseForge API key in `CURSEFORGE_API_KEY` (create one at https://console.curseforge.com; without it the mods are skipped with a warning); the key never reaches the game server. Your own files in `mods/` are kept.
- The server binds its login to the machine id: mount a fixed one, e.g. `-v ./machine-id:/etc/machine-id:ro` (create it once with `uuidgen | tr -d - > machine-id`).
- The server sizes its memory from the memory limit of the container: set one (`--memory 4g`, compose `mem_limit`), else it plans with the memory of the whole host.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/ips-hosting/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 4096 MB RAM, 2 CPU thread(s), 10 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Hytale. Hytale and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Hytale or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
