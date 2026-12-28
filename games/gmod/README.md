<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Garry's Mod dedicated server

Docker image `ipshosting/gmod`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/gmod/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name gmod \
  -p 27015:27015/udp \
  -p 27015:27015/tcp \
  -p 27005:27005/tcp \
  -v gmod-data:/home/ips-hosting \
  -e GAMEMODE="sandbox" \
  --stop-timeout 15 \
  ipshosting/gmod
```

`docker stop` stops the server gracefully (the image sends `quit` to the server console). Follow the log with `docker logs -f gmod`; `docker attach gmod` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  gmod:
    image: ipshosting/gmod
    restart: unless-stopped
    stop_grace_period: 15s
    stdin_open: true
    tty: true
    ports:
      - "27015:27015/udp"
      - "27015:27015/tcp"
      - "27005:27005/tcp"
    volumes:
      - data:/home/ips-hosting
    environment:
      GAMEMODE: "sandbox"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `SLOTS` | `20` | Slots (1–128) |
| `TICKRATE` | `66` | Tick rate: `8`, `16`, `33`, `66`, `128` |
| `GSLT` |  | Game Server Login Token |
| `GAMEMODE` | `sandbox` | Game mode |
| `MAP` | `gm_construct` | Start map |
| `HOST_WORKSHOP_COLLECTION` |  | Steam collection (1–) |
| `NOWORKSHOP` | `0` | Disable Workshop: `1` or `0` |
| `NOADDONS` | `0` | Disable addons: `1` or `0` |
| `HELPER_ADDON` | `1` | IPS Hosting helper addon: `1` or `0` |
| `VYHUB` | `0` | VyHub: `1` or `0` |
| `VYHUB_API_URL` |  | VyHub API address |
| `VYHUB_API_KEY` |  | VyHub API key |
| `VYHUB_SERVER_ID` |  | VyHub server ID |
| `INSECURE` | `0` | Disable Valve Anti-Cheat: `1` or `0` |
| `DISABLELUAREFRESH` | `1` | Disable Lua refresh: `1` or `0` |
| `NOBOTS` | `0` | Disable bots: `1` or `0` |
| `USE_X64` | `0` | Use the 64-bit version: `1` or `0` |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 27015 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 27015 | TCP | `CARTRIDGE_PORT_RCON` | rcon |
| 27005 | TCP | `CARTRIDGE_PORT_CLIENT` | client |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=27115 -p 27115:27115/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 15 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Garry's Mod. Garry's Mod and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Garry's Mod or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
