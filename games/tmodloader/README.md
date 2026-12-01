<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# tModLoader dedicated server

Docker image `ipshosting/tmodloader`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/tmodloader/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name tmodloader \
  -p 7777:7777/tcp \
  -v tmodloader-data:/home/container \
  -e WORLD_NAME="world" \
  --stop-timeout 95 \
  ipshosting/tmodloader
```

`docker stop` stops the server gracefully (the image sends `exit` to the server console). Follow the log with `docker logs -f tmodloader`; `docker attach tmodloader` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  tmodloader:
    image: ipshosting/tmodloader
    restart: unless-stopped
    stop_grace_period: 95s
    stdin_open: true
    tty: true
    ports:
      - "7777:7777/tcp"
    volumes:
      - data:/home/container
    environment:
      WORLD_NAME: "world"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `WORLD_NAME` | `world` | World name |
| `WORLD_SIZE` | `2` | World size: `1`, `2`, `3` |
| `DIFFICULTY` | `0` | Difficulty: `0`, `1`, `2`, `3` |
| `SEED` |  | Seed |
| `MAX_PLAYERS` | `8` | Max players (1–255) |
| `PASSWORD` |  | Server password |
| `MOTD` | `Willkommen!` | Message of the day |
| `SECURE` | `0` | Cheat protection: `1` or `0` |
| `NPC_STREAM` | `60` | NPC stream (0–60) |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 7777 | TCP | `CARTRIDGE_PORT_GAME` | game |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=7877 -p 7877:7877/tcp`).

## Good to know

- The game is installed on the first start and again after an update of the image. `CARTRIDGE_UPDATE=true` reinstalls it on every start.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 2 CPU thread(s), 3 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of tModLoader. tModLoader and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain tModLoader or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
