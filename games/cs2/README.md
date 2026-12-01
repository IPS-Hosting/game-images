<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Counter-Strike 2 dedicated server

Docker image `ipshosting/cs2`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/cs2/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name cs2 \
  -p 27015:27015/udp \
  -p 27015:27015/tcp \
  -p 27020:27020/udp \
  -v cs2-data:/home/container \
  -e NAME="Mein CS2 Server" \
  --stop-timeout 20 \
  ipshosting/cs2
```

`docker stop` stops the server gracefully (the image sends `quit` to the server console). Follow the log with `docker logs -f cs2`; `docker attach cs2` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  cs2:
    image: ipshosting/cs2
    restart: unless-stopped
    stop_grace_period: 20s
    stdin_open: true
    tty: true
    ports:
      - "27015:27015/udp"
      - "27015:27015/tcp"
      - "27020:27020/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein CS2 Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein CS2 Server` | Server name |
| `PASSWORD` |  | Server password |
| `MAX_PLAYERS` | `12` | Max players (2–64) |
| `GSLT` |  | Game Server Login Token |
| `VAC` | `1` | VAC enabled: `1` or `0` |
| `MAP` | `de_dust2` | Start map: `de_dust2`, `de_mirage`, `de_inferno`, `de_nuke`, `de_overpass`, `de_ancient`, `de_anubis`, `de_vertigo`, `cs_office`, `cs_italy` |
| `GAME_TYPE` | `0` | Game type: `0`, `1`, `3` |
| `GAME_MODE` | `1` | Game mode: `0`, `1`, `2` |
| `RCON_PASSWORD` |  | RCON password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 27015 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 27015 | TCP | `CARTRIDGE_PORT_RCON` | rcon |
| 27020 | UDP | `CARTRIDGE_PORT_TV` | tv |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=27115 -p 27115:27115/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 4096 MB RAM, 2 CPU thread(s), 60 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Counter-Strike 2. Counter-Strike 2 and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Counter-Strike 2 or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
