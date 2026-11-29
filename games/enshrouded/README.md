<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Enshrouded dedicated server

Docker image `ipshosting/enshrouded`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/enshrouded/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name enshrouded \
  -p 15636:15636/udp \
  -p 15637:15637/udp \
  -v enshrouded-data:/home/container \
  -e ADMIN_PASSWORD="..." \
  -e FRIEND_PASSWORD="..." \
  -e GUEST_PASSWORD="..." \
  --stop-timeout 65 \
  ipshosting/enshrouded
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f enshrouded`; `docker attach enshrouded` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  enshrouded:
    image: ipshosting/enshrouded
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "15636:15636/udp"
      - "15637:15637/udp"
    volumes:
      - data:/home/container
    environment:
      ADMIN_PASSWORD: "..."
      FRIEND_PASSWORD: "..."
      GUEST_PASSWORD: "..."
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Enshrouded Server` | Server name |
| `MAX_PLAYERS` | `16` | Max players (1–16) |
| `GAME_SETTINGS_PRESET` | `Default` | Difficulty preset: `Default`, `Relaxed`, `Hard`, `Survival`, `Custom` |
| `ADMIN_PASSWORD` | *generated* | Admin password |
| `FRIEND_PASSWORD` | *generated* | Friend password |
| `GUEST_PASSWORD` | *generated* | Guest password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 15636 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 15637 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=15736 -p 15736:15736/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/container/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 6144 MB RAM, 4 CPU thread(s), 10 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
