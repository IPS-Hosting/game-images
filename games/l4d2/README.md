<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Left 4 Dead 2 dedicated server

Docker image `ipshosting/l4d2`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/l4d2/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name l4d2 \
  -p 27015:27015/udp \
  -p 27015:27015/tcp \
  -v l4d2-data:/home/container \
  -e NAME="Mein Left 4 Dead 2 Server" \
  --stop-timeout 20 \
  ipshosting/l4d2
```

`docker stop` stops the server gracefully (the image sends `quit` to the server console). Follow the log with `docker logs -f l4d2`; `docker attach l4d2` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  l4d2:
    image: ipshosting/l4d2
    restart: unless-stopped
    stop_grace_period: 20s
    stdin_open: true
    tty: true
    ports:
      - "27015:27015/udp"
      - "27015:27015/tcp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein Left 4 Dead 2 Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Left 4 Dead 2 Server` | Server name |
| `PASSWORD` |  | Server password |
| `MAP` | `c1m1_hotel` | Start map |
| `GAME_MODE` | `coop` | Game mode: `coop`, `realism`, `versus`, `survival`, `scavenge` |
| `DIFFICULTY` | `Normal` | Difficulty: `Easy`, `Normal`, `Hard`, `Impossible` |
| `LOBBY_ONLY` | `0` | Lobby connections only: `1` or `0` |
| `GSLT` |  | Game Server Login Token |
| `RCON_PASSWORD` |  | RCON password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 27015 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 27015 | TCP | `CARTRIDGE_PORT_RCON` | rcon |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=27115 -p 27115:27115/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 1024 MB RAM, 1 CPU thread(s), 15 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Left 4 Dead 2. Left 4 Dead 2 and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Left 4 Dead 2 or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
