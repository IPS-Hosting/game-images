<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Vintage Story dedicated server

Docker image `ipshosting/vintagestory`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/vintagestory/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name vintagestory \
  -p 42420:42420/tcp \
  -p 42420:42420/udp \
  -v vintagestory-data:/home/container \
  -e NAME="Vintage Story Server" \
  --stop-timeout 65 \
  ipshosting/vintagestory
```

`docker stop` stops the server gracefully (the image sends `/stop` to the server console). Follow the log with `docker logs -f vintagestory`; `docker attach vintagestory` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  vintagestory:
    image: ipshosting/vintagestory
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "42420:42420/tcp"
      - "42420:42420/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Vintage Story Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Vintage Story Server` | Server name |
| `PASSWORD` |  | Server password |
| `MAX_PLAYERS` | `16` | Max players (1–256) |
| `MOTD` | `Willkommen {0}, viel Spaß!` | Message of the day |
| `PUBLIC` | `0` | Show in server list: `1` or `0` |
| `PLAY_STYLE` | `surviveandbuild` | Play style: `surviveandbuild`, `exploration`, `wildernesssurvival`, `creativebuilding` |
| `SEED` |  | Seed |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 42420 | TCP | `CARTRIDGE_PORT_GAME` | game |
| 42420 | UDP | `CARTRIDGE_PORT_GAME_UDP` | game_udp |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=42520 -p 42520:42520/tcp`).

## Good to know

- The game is installed on the first start and again after an update of the image. `CARTRIDGE_UPDATE=true` reinstalls it on every start.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 2 CPU thread(s), 4 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
