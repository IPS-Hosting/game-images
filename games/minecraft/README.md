<!-- Generated from game.yaml by `cartridge readme`. Do not edit. -->
# Minecraft dedicated server

Docker image `ipshosting/minecraft`: the game server installs itself on the first start, keeps its data in one volume and is configured with environment variables. It is built from the [game definition](https://github.com/IPS-Hosting/game-images/blob/main/games/minecraft/game.yaml) that [IPS Hosting](https://www.ips-hosting.com/) uses for its game servers.

## Quick start

```sh
docker run -d -it --name minecraft \
  -p 25565:25565/udp \
  -p 25565:25565/tcp \
  -p 25575:25575/tcp \
  -v minecraft-data:/data \
  -e MINECRAFT_VERSION="LATEST" \
  -e EULA="1" \
  --stop-timeout 35 \
  ipshosting/minecraft
```

`docker stop` stops the server gracefully. Follow the log with `docker logs -f minecraft`; `docker attach minecraft` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  minecraft:
    image: ipshosting/minecraft
    restart: unless-stopped
    stop_grace_period: 35s
    stdin_open: true
    tty: true
    ports:
      - "25565:25565/udp"
      - "25565:25565/tcp"
      - "25575:25575/tcp"
    volumes:
      - data:/data
    environment:
      MINECRAFT_VERSION: "LATEST"
      EULA: "1"
volumes:
  data:
```

## Tags

One image per JAVA_VERSION:

| Tag | JAVA_VERSION |
|---|---|
| `java-latest`, `latest` | LATEST |
| `java11` | 11 |
| `java16` | 16 |
| `java17` | 17 |
| `java17-graalvm` | 17-graalvm |
| `java21` | 21 |
| `java21-graalvm` | 21-graalvm |
| `java25` | 25 |
| `java25-graalvm` | 25-graalvm |
| `java8` | 8 |
| `stable` | STABLE |

Every build also gets a date tag (`YYYY.MM.DD`, `<tag>-YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `TYPE` | `Vanilla` | Type: `Vanilla`, `Paper`, `Fabric`, `Forge`, `Sponge`, `CurseForge`, `Feed the Beast`, `Modrinth`, `GT New Horizons`, `Custom` |
| `MINECRAFT_VERSION` | `LATEST` | Minecraft-Version |
| `CUSTOM_SERVER` |  | Custom Server |
| `FABRIC_LAUNCHER_VERSION` |  | Fabric-Launcher-Version |
| `FABRIC_LOADER_VERSION` |  | Fabric-Loader-Version |
| `FORGE_VERSION` | `RECOMMENDED` | Forge-Version |
| `CF_MODPACK` |  | Modpack |
| `CF_API_KEY` |  | CurseForge-API-Key |
| `FTB_MODPACK_ID` |  | Modpack-ID (1–) |
| `FTB_MODPACK_VERSION_ID` |  | Modpack-Versions-ID (1–) |
| `MODRINTH_MODPACK` |  | Modrinth-Modpack |
| `EULA` | `0` | Accept EULA: `1` or `0` |
| `INIT_HEAP_MEMORY_PERCENTAGE` |  | Initial heap (%) (0–100) |
| `USE_AIKAR_FLAG` |  | Use Aikar flags: `1` or `0` |
| `USE_MEOWICE_FLAGS` |  | Use MeowIce flags: `1` or `0` |
| `MAX_PLAYERS` | `20` | Maximale Spieler (Slots) (1–10000) |
| `GAME_MODE` | `survival` | Game Mode: `survival`, `creative`, `adventure`, `spectator` |
| `FORCE_GAMEMODE` | `0` | Gamemode erzwingen: `1` or `0` |
| `MOTD` | `A Minecraft server powered by ips-hosting.com` | Nachricht des Tages |
| `DIFFICULTY` | `easy` | Schwierigkeitsgrad: `peaceful`, `easy`, `normal`, `hard` |
| `LEVEL` | `world` | Weltname |
| `LEVEL_TYPE` | `DEFAULT` | Welttyp |
| `LEVEL_SEED` |  | Level-Seed |
| `LEVEL_GENERATOR_SETTINGS` |  | Weltgenerator-Einstellungen |
| `MAX_WORLD_SIZE` | `29999984` | Maximale Weltgröße (1–29999984) |
| `MAX_BUILD_HEIGHT` | `256` | Maximale Bauhöhe (1–) |
| `GENERATE_STRUCTURES` | `1` | Strukturen generieren: `1` or `0` |
| `ALLOW_NETHER` | `1` | Nether erlauben: `1` or `0` |
| `SPAWN_PROTECTION` | `16` | Spawn-Schutz (0–) |
| `RESOURCE_PACK` |  | Server-Resource-Pack |
| `RESOURCE_PACK_SHA1` |  | Server-Resource-Pack-Prüfsumme |
| `ICON` |  | Server-Icon |
| `VIEW_DISTANCE` | `10` | Sichtdistanz (2–32) |
| `SIMULATION_DISTANCE` |  | Simulationsdistanz (2–32) |
| `MAX_TICK_TIME` | `60000` | Maximale Tick-Zeit (-1–) |
| `SYNC_CHUNK_WRITES` |  | Synchrones Chunk-Speichern: `1` or `0` |
| `ENTITY_BROADCAST_RANGE_PERCENTAGE` |  | Entity-Sichtweite (%) (10–1000) |
| `NETWORK_COMPRESSION_THRESHOLD` |  | Netzwerkkompression ab (Bytes) (-1–) |
| `USE_NATIVE_TRANSPORT` |  | Native Transport: `1` or `0` |
| `ONLINE_MODE` | `1` | Online-Modus: `1` or `0` |
| `WHITELIST` | `0` | Whitelist: `1` or `0` |
| `PREVENT_PROXY_CONNECTIONS` |  | Proxy-Verbindungen verhindern: `1` or `0` |
| `OP_PERMISSION_LEVEL` |  | OP-Berechtigungsstufe (1–4) |
| `FUNCTION_PERMISSION_LEVEL` |  | Funktions-Berechtigungsstufe (1–4) |
| `PLAYER_IDLE_TIMEOUT` |  | AFK-Kick (Minuten) (0–) |
| `ENABLE_STATUS` |  | Status anzeigen: `1` or `0` |
| `PVP_ENABLED` | `1` | PvP-Modus: `1` or `0` |
| `HARDCORE` | `0` | Hardcore-Modus: `1` or `0` |
| `ALLOW_FLIGHT` | `0` | Flug erlauben: `1` or `0` |
| `ANNOUNCE_PLAYER_ACHIEVEMENTS` | `1` | Spieler-Achievements ankündigen: `1` or `0` |
| `ENABLE_COMMAND_BLOCK` | `0` | Command-Blöcke: `1` or `0` |
| `SPAWN_ANIMALS` | `1` | Tiere spawnen: `1` or `0` |
| `SPAWN_MONSTERS` | `1` | Monster spawnen: `1` or `0` |
| `SPAWN_NP_CS` | `1` | NPCs spawnen: `1` or `0` |
| `SNOOPER` | `1` | Snooper: `1` or `0` |
| `RCON_ENABLED` | `0` | Rcon: `1` or `0` |
| `RCON_PASSWORD` |  | RCON-Passwort |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 25565 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 25565 | TCP | `CARTRIDGE_PORT_QUERY` | query |
| 25575 | TCP | `CARTRIDGE_PORT_RCON` | rcon |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=25665 -p 25665:25665/udp`).

## Good to know

- The server sizes its memory from the memory limit of the container: set one (`--memory 4g`, compose `mem_limit`), else it plans with the memory of the whole host.
- You have to accept the Minecraft EULA to start the server.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 5 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.
