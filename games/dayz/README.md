<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# DayZ dedicated server

Docker image `ipshosting/dayz`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/dayz/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name dayz \
  -p 2302:2302/udp \
  -p 2305:2305/udp \
  -p 27016:27016/udp \
  -v dayz-data:/home/container \
  -e NAME="Mein DayZ Server" \
  -e STEAM_USERNAME=... -e STEAM_PASSWORD=... \
  --stop-timeout 65 \
  ipshosting/dayz
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f dayz`; `docker attach dayz` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  dayz:
    image: ipshosting/dayz
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "2302:2302/udp"
      - "2305:2305/udp"
      - "27016:27016/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein DayZ Server"
      STEAM_USERNAME: "..."
      STEAM_PASSWORD: "..."
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein DayZ Server` | Server name |
| `PASSWORD` |  | Server password |
| `ADMIN_PASSWORD` | *generated* | Admin password |
| `RCON_PASSWORD` | *generated* | BattlEye RCon password |
| `MAX_PLAYERS` | `60` | Max players (1–127) |
| `MISSION` | `dayzOffline.chernarusplus` | Mission |
| `DISABLE3RD_PERSON` | `0` | Disable third person: `1` or `0` |
| `DISABLE_CROSSHAIR` | `0` | Disable crosshair: `1` or `0` |
| `DISABLE_PERSONAL_LIGHT` | `1` | Disable personal light: `1` or `0` |
| `DARKER_NIGHTS` | `0` | Darker nights: `1` or `0` |
| `DISABLE_VO_N` | `0` | Disable voice chat: `1` or `0` |
| `TIME_ACCELERATION` | `12` | Time acceleration (0–24) |
| `NIGHT_TIME_ACCELERATION` | `1` | Night acceleration (0.1–64) |
| `PERSISTENT_TIME` | `0` | Persistent time: `1` or `0` |
| `INSTANCE_ID` | `1` | Instance ID (1–2147483647) |
| `MODS` |  | Client mods |
| `SERVER_MODS` |  | Server mods |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 2302 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 2305 | UDP | `CARTRIDGE_PORT_RCON` | rcon |
| 27016 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=2402 -p 2402:2402/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The dedicated server needs a Steam login: `STEAM_USERNAME` and `STEAM_PASSWORD` of an account that owns the game and does not ask for a Steam Guard code. They are only used for steamcmd and never reach the game server.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/container/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 4096 MB RAM, 2 CPU thread(s), 20 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of DayZ. DayZ and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain DayZ or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
