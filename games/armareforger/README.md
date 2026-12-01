<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
# Arma Reforger dedicated server

Docker image `ipshosting/armareforger`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/armareforger/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name armareforger \
  -p 2001:2001/udp \
  -p 17777:17777/udp \
  -v armareforger-data:/home/container \
  -e NAME="Mein Arma Reforger Server" \
  --stop-timeout 95 \
  ipshosting/armareforger
```

`docker stop` stops the server gracefully (the image sends SIGINT to the server). Follow the log with `docker logs -f armareforger`; `docker attach armareforger` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  armareforger:
    image: ipshosting/armareforger
    restart: unless-stopped
    stop_grace_period: 95s
    stdin_open: true
    tty: true
    ports:
      - "2001:2001/udp"
      - "17777:17777/udp"
    volumes:
      - data:/home/container
    environment:
      NAME: "Mein Arma Reforger Server"
volumes:
  data:
```

Every build also gets a date tag (`YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `NAME` | `Mein Arma Reforger Server` | Server name |
| `PASSWORD` |  | Server password |
| `ADMIN_PASSWORD` | *generated* | Admin password |
| `MAX_PLAYERS` | `32` | Max players (1–128) |
| `SCENARIO_ID` | `{ECC61978EDCC2B5A}Missions/23_Campaign.conf` | Scenario |
| `PUBLIC` | `1` | Show in server list: `1` or `0` |
| `CROSS_PLATFORM` | `1` | Crossplay: `1` or `0` |
| `BATTL_EYE` | `1` | BattlEye: `1` or `0` |
| `DISABLE_THIRD_PERSON` | `0` | Disable third person: `1` or `0` |
| `MAX_FPS` | `60` | Max server FPS (20–120) |
| `BETA_BRANCH` | `public` | Beta branch |
| `BETA_PASSWORD` |  | Beta password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 2001 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 17777 | UDP | `CARTRIDGE_PORT_QUERY` | query |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=2101 -p 2101:2101/udp`).

## Good to know

- Every start updates the game with steamcmd. `CARTRIDGE_UPDATE=false` skips the update, `CARTRIDGE_VALIDATE=true` verifies all game files.
- Set `CARTRIDGE_PUBLIC_IP` to the public IPv4 address of the host: the server announces it to players and server lists.
- Empty passwords and tokens marked *generated* get a random value on the first start, stored in `/home/container/.cartridge/generated-settings.json`.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 6144 MB RAM, 2 CPU thread(s), 20 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Arma Reforger. Arma Reforger and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Arma Reforger or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image, such as SteamCMD of Valve Corporation, and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
