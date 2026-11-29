<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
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
| `WORLD` | `Dedicated` | Welt |
| `PASSWORD` | *set* | Passwort |
| `PUBLIC` | `1` | Öffentlich: `1` or `0` |
| `CROSSPLAY` | `0` | Crossplay: `1` or `0` |
| `SAVEINTERVAL` | `1800` | Speicherintervall (Sekunden) (60–) |
| `BACKUPS` | `4` | Anzahl Backups (1–) |
| `BACKUPSHORT` | `7200` | Erstes Backup nach (Sekunden) (60–) |
| `BACKUPLONG` | `43200` | Weitere Backups alle (Sekunden) (60–) |
| `BETA_BRANCH` | `public` | Beta-Branch |
| `BETA_PASSWORD` |  | Beta-Passwort |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 2456 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 2457 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=2556 -p 2556:2556/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Das Server-Passwort muss aus mindestens 5 Zeichen bestehen.
- Das Server-Passwort darf nicht im Servernamen enthalten sein.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 4 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
