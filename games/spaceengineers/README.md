<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Space Engineers dedicated server

Docker image `ipshosting/spaceengineers`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/spaceengineers/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name spaceengineers \
  -p 27016:27016/udp \
  -p 8766:8766/udp \
  -v spaceengineers-data:/home/container \
  -e NAME="Mein Space Engineers Server" \
  --stop-timeout 125 \
  ipshosting/spaceengineers
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f spaceengineers`; `docker attach spaceengineers` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  spaceengineers:
    image: ipshosting/spaceengineers
    restart: unless-stopped
    stop_grace_period: 125s
    stdin_open: true
    tty: true
    ports:
      - "27016:27016/udp"
      - "8766:8766/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein Space Engineers Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Space Engineers Server` | Server name |
| `DESCRIPTION` | `Ein Space Engineers Server` | Description |
| `MAX_PLAYERS` | `4` | Max players (1–64) |
| `ONLINE_MODE` | `PUBLIC` | Visibility: `PUBLIC`, `FRIENDS`, `PRIVATE` |
| `GAME_MODE` | `Survival` | Game mode: `Survival`, `Creative` |
| `ENABLE_SAVING` | `1` | Saving enabled: `1` or `0` |
| `AUTOSAVE_INTERVAL` | `5` | Autosave interval (minutes) (1–999) |
| `EXPERIMENTAL_MODE` | `0` | Experimental mode: `1` or `0` |
| `INGAME_SCRIPTS` | `0` | In-game scripts: `1` or `0` |
| `REMOTE_API` | `1` | Remote API: `1` or `0` |
| `REMOTE_API_KEY` | *generated* | Remote API key |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 27016 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 8766 | UDP | `CARTRIDGE_PORT_STEAM` | steam |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=27116 -p 27116:27116/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/container/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 6144 MB RAM, 2 CPU thread(s), 12 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Space Engineers. Space Engineers and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Space Engineers or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
