<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Minecraft Bedrock Edition dedicated server

Minecraft for consoles, phones and Windows with crossplay.

Docker image `ipshosting/mcbedrock`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/mcbedrock/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name mcbedrock \
  -p 19132:19132/udp \
  -v mcbedrock-data:/data \
  -e NAME="Minecraft Bedrock Server" \
  -e EULA="1" \
  --stop-timeout 35 \
  ipshosting/mcbedrock
```

`docker stop` stops the server gracefully (the image sends `stop` to the server console). Follow the log with `docker logs -f mcbedrock`; `docker attach mcbedrock` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  mcbedrock:
    image: ipshosting/mcbedrock
    restart: unless-stopped
    stop_grace_period: 35s
    stdin_open: true
    tty: true
    ports:
      - "19132:19132/udp"
    volumes:
      - data:/data
    environment:
      NAME: "Minecraft Bedrock Server"
      EULA: "1"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `EULA` | `0` | Accept EULA: `1` or `0` |
| `NAME` | `Minecraft Bedrock Server` | Server name |
| `GAME_MODE` | `survival` | Game mode: `survival`, `creative`, `adventure` |
| `DIFFICULTY` | `easy` | Difficulty: `peaceful`, `easy`, `normal`, `hard` |
| `MAX_PLAYERS` | `10` | Max players (1–200) |
| `ALLOW_CHEATS` | `0` | Allow cheats: `1` or `0` |
| `DEFAULT_PERMISSION` | `member` | Default permission level: `visitor`, `member`, `operator` |
| `ONLINE_MODE` | `1` | Require Xbox Live sign-in: `1` or `0` |
| `ALLOW_LIST` | `0` | Allowlist enabled: `1` or `0` |
| `WORLD_NAME` | `Bedrock level` | World name |
| `SEED` |  | Seed |
| `VIEW_DISTANCE` | `32` | View distance (chunks) (5–96) |
| `TICK_DISTANCE` | `4` | Tick distance (chunks) (4–12) |
| `VERSION` | `LATEST` | Server version |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 19132 | UDP | `CARTRIDGE_PORT_GAME` | game |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=19232 -p 19232:19232/udp`).

## Good to know

- Please accept the Minecraft EULA in the settings before starting the server.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 1024 MB RAM, 1 CPU thread(s), 3 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
