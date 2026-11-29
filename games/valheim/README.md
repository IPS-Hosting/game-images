<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Valheim dedicated server

Docker image `ipshosting/valheim`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/valheim/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name valheim \
  -p 2456:2456/udp \
  -p 2457:2457/udp \
  -v valheim-data:/home/ips-hosting \
  -e NAME="A Valheim server powered by ips-hosting.com" \
  --stop-timeout 35 \
  ipshosting/valheim
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f valheim`; `docker attach valheim` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  valheim:
    image: ipshosting/valheim
    restart: unless-stopped
    stop_grace_period: 35s
    stdin_open: true
    tty: true
    ports:
      - "2456:2456/udp"
      - "2457:2457/udp"
    volumes:
      - data:/home/ips-hosting
    environment:
      NAME: "A Valheim server powered by ips-hosting.com"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `A Valheim server powered by ips-hosting.com` | Name |
| `WORLD` | `Dedicated` | World |
| `PASSWORD` | *set* | Password |
| `PUBLIC` | `1` | Public: `1` or `0` |
| `CROSSPLAY` | `0` | Crossplay: `1` or `0` |
| `SAVEINTERVAL` | `1800` | Save interval (seconds) (60–) |
| `BACKUPS` | `4` | Number of backups (1–) |
| `BACKUPSHORT` | `7200` | First backup after (seconds) (60–) |
| `BACKUPLONG` | `43200` | Further backups every (seconds) (60–) |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 2456 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 2457 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=2556 -p 2556:2556/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server password must be at least 5 characters long.
- The server password must not be part of the server name.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 4 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Valheim. Valheim and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Valheim or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
