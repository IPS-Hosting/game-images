<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Eco dedicated server

Docker image `ipshosting/eco`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/eco/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name eco \
  -p 3000:3000/udp \
  -p 3001:3001/tcp \
  -v eco-data:/home/ips-hosting \
  -e BETA_BRANCH="..." \
  --stop-timeout 65 \
  ipshosting/eco
```

`docker stop` stops the server gracefully. Follow the log with `docker logs -f eco`; `docker attach eco` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  eco:
    image: ipshosting/eco
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "3000:3000/udp"
      - "3001:3001/tcp"
    volumes:
      - data:/home/ips-hosting
    environment:
      BETA_BRANCH: "..."
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `BETA_BRANCH` |  | Beta branch |
| `BETA_PASSWORD` |  | Beta password |
| `USER_TOKEN` |  | Server token |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 3000 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 3001 | TCP | `CARTRIDGE_PORT_WEB` | web |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=3100 -p 3100:3100/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 4096 MB RAM, 2 CPU thread(s), 10 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
