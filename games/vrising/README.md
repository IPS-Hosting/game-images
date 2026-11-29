<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# V Rising dedicated server

Docker image `ipshosting/vrising`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/vrising/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name vrising \
  -p 27015:27015/udp \
  -p 27016:27016/udp \
  -v vrising-data:/home/ips-hosting \
  -e SERVER_NAME="..." \
  --stop-timeout 35 \
  ipshosting/vrising
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f vrising`; `docker attach vrising` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  vrising:
    image: ipshosting/vrising
    restart: unless-stopped
    stop_grace_period: 35s
    stdin_open: true
    tty: true
    ports:
      - "27015:27015/udp"
      - "27016:27016/udp"
    volumes:
      - data:/home/ips-hosting
    environment:
      SERVER_NAME: "..."
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `SERVER_NAME` |  | Server name |
| `SAVE_NAME` |  | Save name |
| `MAX_CONNECTED_USERS` |  | Max players (1–128) |
| `MAX_CONNECTED_ADMINS` |  | Admin slots (0–32) |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 27015 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 27016 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=27115 -p 27115:27115/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 4096 MB RAM, 2 CPU thread(s), 8 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
