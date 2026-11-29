<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Project Zomboid dedicated server

Docker image `ipshosting/pz`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/pz/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name pz \
  -p 8766:8766/udp \
  -p 16261:16261/udp \
  -v pz-data:/home/ips-hosting \
  -e SERVER_NAME="servertest" \
  --stop-timeout 65 \
  ipshosting/pz
```

`docker stop` stops the server gracefully (the image sends `quit` to the server console). Follow the log with `docker logs -f pz`; `docker attach pz` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  pz:
    image: ipshosting/pz
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "8766:8766/udp"
      - "16261:16261/udp"
    volumes:
      - data:/home/ips-hosting
    environment:
      SERVER_NAME: "servertest"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `SERVER_NAME` | `servertest` | Server config name |
| `ADMIN_USERNAME` | `admin` | Admin username |
| `ADMIN_PASSWORD` | *generated* | Admin password |
| `STEAM_VAC` | `1` | VAC enabled: `1` or `0` |
| `NO_STEAM` | `0` | No Steam: `1` or `0` |
| `DEBUG` | `0` | Debug mode: `1` or `0` |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 8766 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 16261 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=8866 -p 8866:8866/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server sizes its memory from the memory limit of the container: set one (`--memory 4g`, compose `mem_limit`), else it plans with the memory of the whole host.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/ips-hosting/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 4096 MB RAM, 2 CPU thread(s), 10 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Project Zomboid. Project Zomboid and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Project Zomboid or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
