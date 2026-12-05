<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# ARK: Survival Evolved dedicated server

Docker image `ipshosting/ark`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/ark/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name ark \
  -p 7777:7777/udp \
  -p 7778:7778/udp \
  -p 27015:27015/udp \
  -p 27020:27020/tcp \
  -v ark-data:/home/ips-hosting \
  -e SESSION_NAME="ARK: Survival Evolved [ips-hosting.com]" \
  --stop-timeout 65 \
  ipshosting/ark
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f ark`; `docker attach ark` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  ark:
    image: ipshosting/ark
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "7777:7777/udp"
      - "7778:7778/udp"
      - "27015:27015/udp"
      - "27020:27020/tcp"
    volumes:
      - data:/home/ips-hosting
    environment:
      SESSION_NAME: "ARK: Survival Evolved [ips-hosting.com]"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `SESSION_NAME` | `ARK: Survival Evolved [ips-hosting.com]` | Server name |
| `SLOTS` | `8` | Slots (1–127) |
| `SERVER_PASSWORD` |  | Server password |
| `MAP` | `TheIsland` | Map |
| `FORCE_ALLOW_CAVE_FLYERS` | `0` | Allow flyers in caves: `1` or `0` |
| `ALLOW_FLYER_CARRY_PV_E` | `0` | Flyers can carry in PvE: `1` or `0` |
| `MODS` |  | Mods (JSON list, e.g. ["a","b"]) |
| `SERVER_ADMIN_PASSWORD` |  | Admin password |
| `EXCLUSIVE_JOIN` | `0` | Enable whitelist: `1` or `0` |
| `RCON_ENABLED` | `0` | Enable RCON: `1` or `0` |
| `SERVERGAMELOG` | `0` | Server game log: `1` or `0` |
| `SERVERGAMELOGINCLUDETRIBELOGS` | `0` | Tribe logs in the server game log: `1` or `0` |
| `NO_BATTLEYE` | `0` | Disable BattlEye: `1` or `0` |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 7777 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 7778 | UDP | `CARTRIDGE_PORT_RAWSOCKET` | rawsocket |
| 27015 | UDP | `CARTRIDGE_PORT_QUERY` | query |
| 27020 | TCP | `CARTRIDGE_PORT_RCON` | rcon |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=7877 -p 7877:7877/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Set `CARTRIDGE_PUBLIC_IP` to the public IPv4 address of the host: the server announces it to players and server lists.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 8192 MB RAM, 2 CPU thread(s), 30 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of ARK: Survival Evolved. ARK: Survival Evolved and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain ARK: Survival Evolved or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
