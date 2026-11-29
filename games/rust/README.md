<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Rust dedicated server

Docker image `ipshosting/rust`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/rust/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name rust \
  -p 28015:28015/udp \
  -p 28015:28015/tcp \
  -p 28016:28016/udp \
  -p 28082:28082/tcp \
  -v rust-data:/home/ips-hosting \
  -e CARTRIDGE_SETTING_HOSTNAME="A Rust server" \
  --stop-timeout 65 \
  ipshosting/rust
```

`docker stop` stops the server gracefully (the image sends `quit` to the server console). Follow the log with `docker logs -f rust`; `docker attach rust` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  rust:
    image: ipshosting/rust
    restart: unless-stopped
    stop_grace_period: 65s
    stdin_open: true
    tty: true
    ports:
      - "28015:28015/udp"
      - "28015:28015/tcp"
      - "28016:28016/udp"
      - "28082:28082/tcp"
    volumes:
      - data:/home/ips-hosting
    environment:
      CARTRIDGE_SETTING_HOSTNAME: "A Rust server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `CARTRIDGE_SETTING_HOSTNAME` | `A Rust server` | Server name |
| `DESCRIPTION` | `Powered by IPS Hosting` | Description |
| `URL` | `https://www.ips-hosting.com` | URL |
| `HEADER_IMAGE` |  | Header image |
| `LOGO_IMAGE` |  | Logo |
| `GAMEMODE` | `vanilla` | Game mode |
| `MAX_PLAYERS` | `25` | Slots (1–500) |
| `TICKRATE` | `30` | Tick rate (15–100) |
| `SAVE_INTERVAL` | `300` | Save interval (seconds) (30–600) |
| `TAGS` |  | Tags |
| `LEVEL` | `Procedural Map` | Map: `Procedural Map`, `Barren`, `Craggy Island`, `Hapis`, `Savas Island` |
| `WORLD_SIZE` | `3000` | World size (1000–6000) |
| `SEED` |  | Seed (1–2147483647) |
| `SALT` |  | Salt (1–2147483647) |
| `LEVEL_URL` |  | Custom map (URL) |
| `RCON_PASSWORD` |  | RCON password |
| `RCON_WEB` | `1` | RCON Web: `1` or `0` |
| `DISABLE_RUST_PLUS` | `0` | Disable Rust+: `1` or `0` |
| `CENTRALIZED_BANNING_ENDPOINT` |  | Centralized Banning Endpoint |
| `CENTRALIZED_BANNING_FAILURE_MODE` | `0` | Centralized banning failure mode: `0`, `1` |
| `CENTRALIZED_BANNING_TIMEOUT` | `5` | Centralized banning timeout (seconds) (1–60) |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 28015 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 28015 | TCP | `CARTRIDGE_PORT_RCON` | rcon |
| 28016 | UDP | `CARTRIDGE_PORT_QUERY` | query |
| 28082 | TCP | `CARTRIDGE_PORT_APP` | app |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=28115 -p 28115:28115/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Set `CARTRIDGE_PUBLIC_IP` to the public IPv4 address of the host: the server announces it to players and server lists.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 8192 MB RAM, 2 CPU thread(s), 25 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Rust. Rust and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Rust or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
