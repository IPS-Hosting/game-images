<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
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
| `java25`, `latest` | 25 |
| `java11` | 11 |
| `java17` | 17 |
| `java21` | 21 |
| `java8` | 8 |

Every build also gets a date tag (`YYYY.MM.DD`, `<tag>-YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `TYPE` | `BUNGEECORD` | Type: `BUNGEECORD`, `WATERFALL`, `VELOCITY`, `CUSTOM` |
| `BUNGEE_JAR_URL` |  | Bungee JAR URL |
| `WATERFALL_VERSION` |  | Waterfall version |
| `WATERFALL_BUILD_ID` |  | Waterfall build ID |
| `VELOCITY_VERSION` |  | Velocity version |
| `VELOCITY_BUILD_ID` |  | Velocity build ID |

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

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Bungeecord. Bungeecord and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Bungeecord or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
