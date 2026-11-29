<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Don't Starve Together dedicated server

Docker image `ipshosting/dst`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/dst/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name dst \
  -p 10999:10999/udp \
  -p 10998:10998/udp \
  -v dst-data:/home/container \
  -e NAME="..." \
  --stop-timeout 65 \
  ipshosting/dst
```

`docker stop` stops the server gracefully (the image sends `c_shutdown()` to the server console). Follow the log with `docker logs -f dst`; `docker attach dst` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  dst:
    image: ipshosting/dst
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "10999:10999/udp"
      - "10998:10998/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "..."
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `CLUSTER_TOKEN` |  | Cluster token |
| `NAME` | `Mein Don't Starve Together Server` | Server name |
| `DESCRIPTION` | `Ein Server von ips-hosting.com` | Description |
| `PASSWORD` |  | Server password |
| `MAX_PLAYERS` | `6` | Max players (1–64) |
| `CAVES` | `1` | Caves: `1` or `0` |
| `GAME_MODE` | `survival` | Game mode: `survival`, `endless`, `wilderness` |
| `INTENTION` | `cooperative` | Server playstyle: `cooperative`, `social`, `competitive`, `madness` |
| `PVP` | `0` | PvP: `1` or `0` |
| `PAUSE_WHEN_EMPTY` | `1` | Pause when empty: `1` or `0` |
| `CLUSTER_KEY` | *generated* | Shard key |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 10999 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 10998 | UDP | `CARTRIDGE_PORT_CAVES` | caves |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=11099 -p 11099:11099/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/container/.cartridge/generated-settings.json`.
- The server does not start without a cluster token from Klei. Please enter the token in the settings.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 2 CPU thread(s), 5 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Don't Starve Together. Don't Starve Together and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Don't Starve Together or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
