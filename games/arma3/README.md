<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# ARMA 3 dedicated server

Docker image `ipshosting/arma3`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/arma3/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name arma3 \
  -p 2302:2302/udp \
  -p 2303:2303/udp \
  -p 2304:2304/udp \
  -p 2305:2305/udp \
  -p 2306:2306/udp \
  -v arma3-data:/home/ips-hosting \
  -e BASIC_CONFIG="basic.cfg" \
  -e STEAM_USERNAME=... -e STEAM_PASSWORD=... \
  --stop-timeout 25 \
  ipshosting/arma3
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f arma3`; `docker attach arma3` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  arma3:
    image: ipshosting/arma3
    restart: unless-stopped
    stop_grace_period: 25s
    stdin_open: true
    tty: true
    ports:
      - "2302:2302/udp"
      - "2303:2303/udp"
      - "2304:2304/udp"
      - "2305:2305/udp"
      - "2306:2306/udp"
    volumes:
      - data:/home/ips-hosting
    environment:
      BASIC_CONFIG: "basic.cfg"
      STEAM_USERNAME: "..."
      STEAM_PASSWORD: "..."
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `BASIC_CONFIG` | `basic.cfg` | Basic config file |
| `CONFIG` | `server.cfg` | Server config file |
| `PROFILE_NAME` | `server` | Profile name |
| `LIMIT_FPS` | `50` | FPS limit (5–1000) |
| `AUTO_INIT` | `0` | Auto Init: `1` or `0` |
| `LOAD_MISSION_TO_MEMORY` | `0` | Load mission to memory: `1` or `0` |
| `USE_X64` | `1` | Use 64-bit server: `1` or `0` |
| `MODS` |  | Mods (JSON list, e.g. ["a","b"]) |
| `SERVER_MODS` |  | Server mods (JSON list, e.g. ["a","b"]) |
| `EXTRACT_MOD_KEYS` | `1` | Extract mod keys: `1` or `0` |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 2302 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 2303 | UDP | `CARTRIDGE_PORT_QUERY` | query |
| 2304 | UDP | `CARTRIDGE_PORT_STEAM` | steam |
| 2305 | UDP | `CARTRIDGE_PORT_VON` | von |
| 2306 | UDP | `CARTRIDGE_PORT_BATTLEYE` | battleye |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=2402 -p 2402:2402/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The dedicated server needs a Steam login: `STEAM_USERNAME` and `STEAM_PASSWORD` of an account that owns the game and does not ask for a Steam Guard code. They are only used for steamcmd and never reach the game server.
- Mods from the Steam Workshop: list the item ids in `MODS` and `SERVER_MODS` (JSON array, e.g. `["450814997"]`). Every start downloads and updates them with steamcmd and links them as `mods/<id>`; other entries are names of your own folders in `mods/`, which are kept.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 4096 MB RAM, 2 CPU thread(s), 20 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of ARMA 3. ARMA 3 and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain ARMA 3 or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
