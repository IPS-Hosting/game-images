<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Core Keeper dedicated server

Docker image `ipshosting/corekeeper`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/corekeeper/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name corekeeper \
  -p 27015:27015/udp \
  -v corekeeper-data:/home/container \
  -e WORLD_NAME="Core Keeper Server" \
  --stop-timeout 35 \
  ipshosting/corekeeper
```

`docker stop` stops the server gracefully. Follow the log with `docker logs -f corekeeper`; `docker attach corekeeper` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  corekeeper:
    image: ipshosting/corekeeper
    restart: unless-stopped
    stop_grace_period: 35s
    stdin_open: true
    tty: true
    ports:
      - "27015:27015/udp"
    volumes:
      - data:/home/container
    environment:
      WORLD_NAME: "Core Keeper Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `WORLD_NAME` | `Core Keeper Server` | World name |
| `WORLD_INDEX` | `0` | World slot (0–99) |
| `SEED` | `0` | Seed (0–) |
| `WORLD_MODE` | `0` | World mode: `0`, `1`, `2`, `4` |
| `MAX_PLAYERS` | `8` | Max players (1–100) |
| `GAME_ID` |  | Game ID |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 27015 | UDP | `CARTRIDGE_PORT_GAME` | game |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=27115 -p 27115:27115/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 3 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
