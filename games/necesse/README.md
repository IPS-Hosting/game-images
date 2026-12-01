<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Necesse dedicated server

Docker image `ipshosting/necesse`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/necesse/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name necesse \
  -p 14159:14159/udp \
  -v necesse-data:/home/container \
  -e WORLD_NAME="Save1" \
  --stop-timeout 65 \
  ipshosting/necesse
```

`docker stop` stops the server gracefully (the image sends `stop` to the server console). Follow the log with `docker logs -f necesse`; `docker attach necesse` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  necesse:
    image: ipshosting/necesse
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "14159:14159/udp"
    volumes:
      - data:/home/container
    environment:
      WORLD_NAME: "Save1"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `WORLD_NAME` | `Save1` | World name |
| `MAX_PLAYERS` | `10` | Max players (1–250) |
| `PASSWORD` |  | Server password |
| `MOTD` |  | Message of the day |
| `PAUSE_WHEN_EMPTY` | `1` | Pause when empty: `1` or `0` |
| `BETA_BRANCH` | `public` | Beta branch |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 14159 | UDP | `CARTRIDGE_PORT_GAME` | game |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=14259 -p 14259:14259/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server sizes its memory from the memory limit of the container: set one (`--memory 4g`, compose `mem_limit`), else it plans with the memory of the whole host.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 1024 MB RAM, 1 CPU thread(s), 2 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Necesse. Necesse and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Necesse or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
