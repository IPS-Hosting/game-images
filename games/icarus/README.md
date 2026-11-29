<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Icarus dedicated server

Docker image `ipshosting/icarus`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/icarus/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name icarus \
  -p 17777:17777/udp \
  -p 27015:27015/udp \
  -v icarus-data:/home/container \
  -e NAME="Mein Icarus Server" \
  --stop-timeout 65 \
  ipshosting/icarus
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f icarus`; `docker attach icarus` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  icarus:
    image: ipshosting/icarus
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "17777:17777/udp"
      - "27015:27015/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein Icarus Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Icarus Server` | Server name |
| `PASSWORD` |  | Server password |
| `MAX_PLAYERS` | `8` | Max players (1–8) |
| `ADMIN_PASSWORD` | *generated* | Admin password |
| `ALLOW_NON_ADMINS_TO_LAUNCH_PROSPECTS` | `1` | Anyone can launch prospects: `1` or `0` |
| `ALLOW_NON_ADMINS_TO_DELETE_PROSPECTS` | `0` | Anyone can delete prospects: `1` or `0` |
| `RESUME_PROSPECT` | `1` | Resume last prospect: `1` or `0` |
| `SHUTDOWN_IF_NOT_JOINED_FOR` | `300` | Return to lobby if nobody joins (seconds) (-1–) |
| `SHUTDOWN_IF_EMPTY_FOR` | `300` | Return to lobby when empty (seconds) (-1–) |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 17777 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 27015 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=17877 -p 17877:17877/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/container/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 8192 MB RAM, 2 CPU thread(s), 20 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Icarus. Icarus and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Icarus or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
