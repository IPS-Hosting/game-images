<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Soulmask dedicated server

Docker image `ipshosting/soulmask`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/soulmask/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name soulmask \
  -p 8777:8777/udp \
  -p 27015:27015/udp \
  -v soulmask-data:/home/container \
  -e NAME="Mein Soulmask Server" \
  --stop-timeout 65 \
  ipshosting/soulmask
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f soulmask`; `docker attach soulmask` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  soulmask:
    image: ipshosting/soulmask
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "8777:8777/udp"
      - "27015:27015/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein Soulmask Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Soulmask Server` | Server name |
| `PASSWORD` |  | Server password |
| `ADMIN_PASSWORD` | *generated* | Admin password |
| `MAX_PLAYERS` | `20` | Max players (1–70) |
| `MAP` | `Level01_Main` | Map: `Level01_Main`, `DLC_Level01_Main` |
| `PVP` | `0` | PvP: `1` or `0` |
| `SAVE_INTERVAL` | `600` | Save interval (seconds) (60–3600) |
| `BACKUP_INTERVAL` | `900` | Backup interval (seconds) (300–86400) |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 8777 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 27015 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=8877 -p 8877:8877/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/container/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 12288 MB RAM, 2 CPU thread(s), 20 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Soulmask. Soulmask and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Soulmask or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
