<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Factorio dedicated server

Docker image `ipshosting/factorio`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/factorio/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name factorio \
  -p 34197:34197/udp \
  -v factorio-data:/home/container \
  -e NAME="Factorio Server" \
  --stop-timeout 65 \
  ipshosting/factorio
```

`docker stop` stops the server gracefully (the image sends `/quit` to the server console). Follow the log with `docker logs -f factorio`; `docker attach factorio` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  factorio:
    image: ipshosting/factorio
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "34197:34197/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Factorio Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Factorio Server` | Server name |
| `VERSION` | `LATEST` | Version |
| `DESCRIPTION` | `Ein Factorio-Server` | Description |
| `MAX_PLAYERS` | `0` | Max players (0–255) |
| `PASSWORD` |  | Server password |
| `PUBLIC` | `0` | Show in server list: `1` or `0` |
| `USERNAME` |  | factorio.com username |
| `TOKEN` |  | factorio.com token |
| `VERIFY_USERS` | `1` | User verification: `1` or `0` |
| `ADMIN_LIST` | `[]` | Admins (JSON list, e.g. ["a","b"]) |
| `SAVE_NAME` | `gamesave` | Save name |
| `AUTOSAVE_INTERVAL` | `10` | Autosave interval (minutes) (1–999) |
| `AUTOSAVE_SLOTS` | `5` | Autosave slots (1–999) |
| `AFK_KICK` | `0` | AFK kick (minutes) (0–999) |
| `PAUSE_WHEN_EMPTY` | `1` | Pause when empty: `1` or `0` |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 34197 | UDP | `CARTRIDGE_PORT_GAME` | game |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=34297 -p 34297:34297/udp`).

## Good to know

- The game is installed on the first start and again after an update of the image. `CARTRIDGE_UPDATE=true` reinstalls it on every start.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 2 CPU thread(s), 3 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Factorio. Factorio and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Factorio or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
