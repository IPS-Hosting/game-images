<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Team Fortress 2 dedicated server

Docker image `ipshosting/tf2`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/tf2/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name tf2 \
  -p 27015:27015/udp \
  -p 27015:27015/tcp \
  -v tf2-data:/home/container \
  -e NAME="Mein Team Fortress 2 Server" \
  --stop-timeout 20 \
  ipshosting/tf2
```

`docker stop` stops the server gracefully (the image sends `quit` to the server console). Follow the log with `docker logs -f tf2`; `docker attach tf2` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  tf2:
    image: ipshosting/tf2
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
      NAME: "Mein Team Fortress 2 Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Team Fortress 2 Server` | Server name |
| `PASSWORD` |  | Server password |
| `MAX_PLAYERS` | `24` | Max players (2–32) |
| `MAP` | `ctf_2fort` | Start map |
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
- Needs at least 1024 MB RAM, 1 CPU thread(s), 30 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
