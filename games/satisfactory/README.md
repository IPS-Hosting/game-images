<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Satisfactory dedicated server

Docker image `ipshosting/satisfactory`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/satisfactory/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name satisfactory \
  -p 7777:7777/udp \
  -p 7777:7777/tcp \
  -p 8888:8888/tcp \
  -p 15777:15777/udp \
  -v satisfactory-data:/home/ips-hosting \
  -e BETA_BRANCH="public" \
  --stop-timeout 35 \
  ipshosting/satisfactory
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f satisfactory`; `docker attach satisfactory` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  satisfactory:
    image: ipshosting/satisfactory
    restart: unless-stopped
    stop_grace_period: 35s
    stdin_open: true
    tty: true
    ports:
      - "7777:7777/udp"
      - "7777:7777/tcp"
      - "8888:8888/tcp"
      - "15777:15777/udp"
    volumes:
      - data:/home/ips-hosting
    environment:
      BETA_BRANCH: "public"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `MAX_PLAYERS` | `4` | Maximale Spieler (1–64) |
| `BETA_BRANCH` | `public` | Beta-Branch |
| `BETA_PASSWORD` |  | Beta-Passwort |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 7777 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 7777 | TCP | `CARTRIDGE_PORT_API` | api |
| 8888 | TCP | `CARTRIDGE_PORT_MESSAGING` | messaging |
| 15777 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=7877 -p 7877:7877/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 8192 MB RAM, 2 CPU thread(s), 15 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
