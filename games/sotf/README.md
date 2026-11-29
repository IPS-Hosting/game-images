<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Sons of the Forest dedicated server

Docker image `ipshosting/sotf`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/sotf/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name sotf \
  -p 8766:8766/udp \
  -p 27016:27016/udp \
  -p 9700:9700/udp \
  -v sotf-data:/home/container \
  -e NAME="Mein Sons of the Forest Server" \
  --stop-timeout 65 \
  ipshosting/sotf
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f sotf`; `docker attach sotf` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  sotf:
    image: ipshosting/sotf
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "8766:8766/udp"
      - "27016:27016/udp"
      - "9700:9700/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein Sons of the Forest Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Sons of the Forest Server` | Server name |
| `PASSWORD` |  | Server password |
| `MAX_PLAYERS` | `8` | Max players (1–8) |
| `GAME_MODE` | `Normal` | Game mode: `Normal`, `Hard`, `HardSurvival`, `Peaceful`, `Custom` |
| `SAVE_MODE` | `Continue` | Save mode: `Continue`, `Overwrite` |
| `SAVE_SLOT` | `1` | Save slot (1–9999999999) |
| `SAVE_INTERVAL` | `600` | Save interval (seconds) (60–) |
| `TREE_REGROWTH` | `1` | Tree regrowth: `1` or `0` |
| `STRUCTURE_DAMAGE` | `1` | Structure damage: `1` or `0` |
| `OWNERS` | `[]` | Owners (SteamID64) (JSON list, e.g. ["a","b"]) |
| `SKIP_NETWORK_TEST` | `1` | Skip network test: `1` or `0` |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 8766 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 27016 | UDP | `CARTRIDGE_PORT_QUERY` | query |
| 9700 | UDP | `CARTRIDGE_PORT_BLOBSYNC` | blobsync |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=8866 -p 8866:8866/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 8192 MB RAM, 2 CPU thread(s), 15 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Sons of the Forest. Sons of the Forest and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Sons of the Forest or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
