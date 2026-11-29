<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# 7 Days to Die dedicated server

Docker image `ipshosting/7dtd`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/7dtd/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name 7dtd \
  -p 26900:26900/udp \
  -p 26900:26900/tcp \
  -p 26901:26901/udp \
  -p 26902:26902/udp \
  -v 7dtd-data:/home/container \
  -e NAME="Mein 7 Days to Die Server" \
  --stop-timeout 125 \
  ipshosting/7dtd
```

`docker stop` stops the server gracefully (the image sends `shutdown` to the server console). Follow the log with `docker logs -f 7dtd`; `docker attach 7dtd` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  7dtd:
    image: ipshosting/7dtd
    restart: unless-stopped
    stop_grace_period: 125s
    stdin_open: true
    tty: true
    ports:
      - "26900:26900/udp"
      - "26900:26900/tcp"
      - "26901:26901/udp"
      - "26902:26902/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein 7 Days to Die Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein 7 Days to Die Server` | Server name |
| `DESCRIPTION` | `Ein 7 Days to Die Server von ips-hosting.com` | Description |
| `PASSWORD` |  | Server password |
| `MAX_PLAYERS` | `8` | Max players (1–32) |
| `VISIBILITY` | `2` | Visibility: `2`, `1`, `0` |
| `EAC` | `1` | Easy Anti-Cheat: `1` or `0` |
| `GAME_WORLD` | `Navezgane` | World: `Navezgane`, `RWG`, `PREGEN06k01`, `PREGEN06k02`, `PREGEN08k01`, `PREGEN08k02`, `PREGEN10k01`, `PREGEN10k02` |
| `WORLD_GEN_SEED` | `ips-hosting` | Random world seed |
| `WORLD_GEN_SIZE` | `6144` | Random world size: `6144`, `8192`, `10240` |
| `SAVE_NAME` | `MyGame` | Save name |
| `DIFFICULTY` | `1` | Difficulty: `0`, `1`, `2`, `3`, `4`, `5` |
| `BLOOD_MOON_FREQUENCY` | `7` | Blood moon every (days) (0–365) |
| `DAY_NIGHT_LENGTH` | `60` | Day length (minutes) (10–240) |
| `PLAYER_KILLING_MODE` | `3` | PvP: `0`, `1`, `2`, `3` |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 26900 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 26900 | TCP | `CARTRIDGE_PORT_GAME_TCP` | game_tcp |
| 26901 | UDP | `CARTRIDGE_PORT_QUERY` | query |
| 26902 | UDP | `CARTRIDGE_PORT_NET` | net |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=27000 -p 27000:27000/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 8192 MB RAM, 2 CPU thread(s), 20 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of 7 Days to Die. 7 Days to Die and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain 7 Days to Die or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
