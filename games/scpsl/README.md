<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# SCP: Secret Laboratory dedicated server

Docker image `ipshosting/scpsl`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/scpsl/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name scpsl \
  -p 7777:7777/udp \
  -p 7777:7777/tcp \
  -v scpsl-data:/home/ips-hosting \
  -e BETA_BRANCH="public" \
  -e EULA="1" \
  --stop-timeout 15 \
  ipshosting/scpsl
```

`docker stop` stops the server gracefully (the image sends `exit` to the server console). Follow the log with `docker logs -f scpsl`; `docker attach scpsl` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  scpsl:
    image: ipshosting/scpsl
    restart: unless-stopped
    stop_grace_period: 15s
    stdin_open: true
    tty: true
    ports:
      - "7777:7777/udp"
      - "7777:7777/tcp"
    volumes:
      - data:/home/ips-hosting
    environment:
      BETA_BRANCH: "public"
      EULA: "1"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `EULA` | `0` | EULA akzeptieren: `1` or `0` |
| `BETA_BRANCH` | `public` | Beta-Branch |
| `BETA_PASSWORD` |  | Beta-Passwort |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 7777 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 7777 | TCP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=7877 -p 7877:7877/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Der Server startet erst, wenn die EULA in den Einstellungen akzeptiert wurde.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 5 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
