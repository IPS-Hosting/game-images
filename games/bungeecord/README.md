<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Bungeecord dedicated server

Minecraft proxy server (BungeeCord, Waterfall or Velocity) that links several Minecraft servers into one network.

Docker image `ipshosting/bungeecord`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/bungeecord/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name bungeecord \
  -p 25577:25577/tcp \
  -v bungeecord-data:/server \
  -e BUNGEE_JAR_URL="..." \
  --stop-timeout 35 \
  ipshosting/bungeecord
```

`docker stop` stops the server gracefully. Follow the log with `docker logs -f bungeecord`; `docker attach bungeecord` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  bungeecord:
    image: ipshosting/bungeecord
    restart: unless-stopped
    stop_grace_period: 35s
    stdin_open: true
    tty: true
    ports:
      - "25577:25577/tcp"
    volumes:
      - data:/server
    environment:
      BUNGEE_JAR_URL: "..."
volumes:
  data:
```

## Tags

One image per JAVA_VERSION:

| Tag | JAVA_VERSION |
|---|---|
| `java17`, `latest` | 17 |
| `java11` | 11 |
| `java8` | 8 |

Every build also gets a date tag (`YYYY.MM.DD`, `<tag>-YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `TYPE` | `BUNGEECORD` | Type: `BUNGEECORD`, `WATERFALL`, `VELOCITY`, `CUSTOM` |
| `BUNGEE_JAR_URL` |  | Bungee-JAR-URL |
| `WATERFALL_VERSION` |  | Waterfall-Version |
| `WATERFALL_BUILD_ID` |  | Waterfall-Build-ID |
| `VELOCITY_VERSION` |  | Velocity-Version |
| `VELOCITY_BUILD_ID` |  | Velocity-Build-ID |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 25577 | TCP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_QUERY=25677 -p 25677:25677/tcp`).

## Good to know

- The server sizes its memory from the memory limit of the container: set one (`--memory 4g`, compose `mem_limit`), else it plans with the memory of the whole host.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 2 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
