<!-- Generated from game.yaml by `cartridge catalog generate`. Do not edit. -->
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
  -e CURSEFORGE_API_KEY=... \
  --stop-timeout 80 \
  ipshosting/minecraft
```

`docker stop` stops the server gracefully. Follow the log with `docker logs -f minecraft`; `docker attach minecraft` opens the server console (detach with Ctrl+P Ctrl+Q).

## Docker Compose

```yaml
services:
  minecraft:
    image: ipshosting/minecraft
    restart: unless-stopped
    stop_grace_period: 80s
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
      CURSEFORGE_API_KEY: "..."
volumes:
  data:
```

## Tags

One image per JAVA_VERSION:

| Tag | JAVA_VERSION |
|---|---|
| `auto`, `latest` | AUTO |
| `java11` | 11 |
| `java16` | 16 |
| `java17` | 17 |
| `java17-graalvm` | 17-graalvm |
| `java21` | 21 |
| `java21-graalvm` | 21-graalvm |
| `java25` | 25 |
| `java25-graalvm` | 25-graalvm |
| `java8` | 8 |
| `java-latest` | LATEST |
| `stable` | STABLE |

Every build also gets a date tag (`YYYY.MM.DD`, `<tag>-YYYY.MM.DD`) that never changes; pin it to update on your own schedule.

## Settings

| Variable | Default | Setting |
|---|---|---|
| `TYPE` | `Vanilla` | Type: `Vanilla`, `Paper`, `Purpur`, `Leaf`, `Folia`, `Fabric`, `Forge`, `NeoForge`, `Quilt`, `Sponge`, `CurseForge`, `Feed the Beast`, `Modrinth`, `GT New Horizons`, `Custom` |
| `MINECRAFT_VERSION` | `LATEST` | Minecraft version |
| `CUSTOM_SERVER` |  | Custom server |
| `FABRIC_LAUNCHER_VERSION` |  | Fabric launcher version |
| `FABRIC_LOADER_VERSION` |  | Fabric loader version |
| `FORGE_VERSION` | `RECOMMENDED` | Forge version |
| `NEOFORGE_VERSION` |  | NeoForge version |
| `QUILT_LOADER_VERSION` |  | Quilt loader version |
| `CF_MODPACK` |  | Modpack |
| `CF_MODPACK_FILE_ID` |  | Modpack file ID (1–) |
| `CF_SERVER_PACK` | `[]` | CurseForge server pack (JSON list, e.g. ["a","b"]) |
| `CF_API_KEY` |  | CurseForge API key |
| `FTB_MODPACK_ID` |  | Modpack ID (1–) |
| `FTB_MODPACK_VERSION_ID` |  | Modpack version ID (1–) |
| `MODRINTH_MODPACK` |  | Modrinth modpack |
| `MODRINTH_MODPACK_VERSION` |  | Modrinth modpack version |
| `MODPACK_MINECRAFT_VERSION` |  | Minecraft version of the modpack |
| `VYHUB` | `0` | VyHub: `1` or `0` |
| `VYHUB_API_URL` |  | VyHub API address |
| `VYHUB_API_KEY` |  | VyHub API key |
| `VYHUB_SERVER_ID` |  | VyHub server ID |
| `EULA` | `0` | Accept EULA: `1` or `0` |
| `INIT_HEAP_MEMORY_PERCENTAGE` |  | Initial heap (%) (0–100) |
| `USE_AIKAR_FLAG` |  | Use Aikar flags: `1` or `0` |
| `USE_MEOWICE_FLAGS` |  | Use MeowIce flags: `1` or `0` |
| `USE_MEOWICE_GRAALVM_FLAGS` |  | Use MeowIce GraalVM flags: `1` or `0` |
| `USE_SIMD_FLAGS` |  | Use SIMD flags: `1` or `0` |
| `JVM_OPTS` |  | Additional JVM options |
| `MAX_PLAYERS` | `20` | Max players (slots) (1–10000) |
| `GAME_MODE` | `survival` | Game Mode: `survival`, `creative`, `adventure`, `spectator` |
| `FORCE_GAMEMODE` | `0` | Force game mode: `1` or `0` |
| `MOTD` | `A Minecraft server powered by ips-hosting.com` | Message of the day |
| `DIFFICULTY` | `easy` | Difficulty: `peaceful`, `easy`, `normal`, `hard` |
| `LEVEL` | `world` | World name |
| `LEVEL_TYPE` | `DEFAULT` | World type |
| `LEVEL_SEED` |  | Level seed |
| `LEVEL_GENERATOR_SETTINGS` |  | World generator settings |
| `MAX_WORLD_SIZE` | `29999984` | Max world size (1–29999984) |
| `GENERATE_STRUCTURES` | `1` | Generate structures: `1` or `0` |
| `ALLOW_NETHER` | `1` | Allow Nether: `1` or `0` |
| `SPAWN_PROTECTION` | `16` | Spawn protection (0–) |
| `RESOURCE_PACK` |  | Server resource pack |
| `RESOURCE_PACK_SHA1` |  | Server resource pack checksum |
| `ICON` |  | Server icon |
| `VIEW_DISTANCE` | `10` | View distance (2–32) |
| `SIMULATION_DISTANCE` |  | Simulation distance (2–32) |
| `MAX_TICK_TIME` | `60000` | Max tick time (-1–) |
| `SYNC_CHUNK_WRITES` |  | Sync chunk writes: `1` or `0` |
| `ENTITY_BROADCAST_RANGE_PERCENTAGE` |  | Entity broadcast range (%) (10–1000) |
| `NETWORK_COMPRESSION_THRESHOLD` |  | Network compression threshold (bytes) (-1–) |
| `USE_NATIVE_TRANSPORT` |  | Native Transport: `1` or `0` |
| `ONLINE_MODE` | `1` | Online mode: `1` or `0` |
| `WHITELIST` | `0` | Whitelist: `1` or `0` |
| `PREVENT_PROXY_CONNECTIONS` |  | Prevent proxy connections: `1` or `0` |
| `OP_PERMISSION_LEVEL` |  | Operator permission level (1–4) |
| `FUNCTION_PERMISSION_LEVEL` |  | Function permission level (1–4) |
| `PLAYER_IDLE_TIMEOUT` |  | AFK kick (minutes) (0–) |
| `ENABLE_STATUS` |  | Show status: `1` or `0` |
| `PVP_ENABLED` | `1` | PvP: `1` or `0` |
| `HARDCORE` | `0` | Hardcore: `1` or `0` |
| `ALLOW_FLIGHT` | `0` | Allow flight: `1` or `0` |
| `ANNOUNCE_PLAYER_ACHIEVEMENTS` | `1` | Announce player achievements: `1` or `0` |
| `ENABLE_COMMAND_BLOCK` | `0` | Command blocks: `1` or `0` |
| `SPAWN_ANIMALS` | `1` | Spawn animals: `1` or `0` |
| `SPAWN_MONSTERS` | `1` | Spawn monsters: `1` or `0` |
| `SPAWN_NP_CS` | `1` | Spawn NPCs: `1` or `0` |
| `RCON_ENABLED` | `0` | RCON: `1` or `0` |
| `RCON_PASSWORD` |  | RCON password |

## Ports

| Port | Protocol | Variable | Port |
|---|---|---|---|
| 25565 | UDP | `CARTRIDGE_PORT_GAME` | game |
| 25565 | TCP | `CARTRIDGE_PORT_QUERY` | query |
| 25575 | TCP | `CARTRIDGE_PORT_RCON` | rcon |

To use another port, set its variable and publish the same port (`-e CARTRIDGE_PORT_GAME=25665 -p 25665:25665/udp`).

## Good to know

- Mods from CurseForge: list the mod ids in `CF_SERVER_PACK` (JSON array, e.g. `["123456", "234567:5012345"]`); `<modId>:<fileId>` pins a file, otherwise every start installs the newest version together with its required dependencies into `modpack-server/`. This needs your own CurseForge API key in `CURSEFORGE_API_KEY` (create one at https://console.curseforge.com; without it the mods are skipped with a warning); the key never reaches the game server. Your own files in `modpack-server/` are kept.
- The server sizes its memory from the memory limit of the container: set one (`--memory 4g`, compose `mem_limit`), else it plans with the memory of the whole host.
- The server only starts once you have accepted the Minecraft EULA in the settings.
- The server runs as uid/gid 1000 (`PUID`, `PGID`); on the first start the image hands the volume to this user.
- Needs at least 2048 MB RAM, 1 CPU thread(s), 5 GB disk space.

## Hosted

No server at hand? [IPS Hosting](https://www.ips-hosting.com/) runs this game server for you, with a web panel, backups, a file manager and one-click updates.

## Legal notice

This is an unofficial image. IPS Hosting is not affiliated with, endorsed, sponsored or approved by the developers or publishers of Minecraft. Minecraft and all related names, logos and trademarks are the property of their respective owners and are used here only to identify the game this image is meant for.

The image does not contain Minecraft or its dedicated server files. It only contains tooling that downloads the dedicated server from the official sources of the game on your own machine when the server is installed or updated, and runs it; the tooling of IPS Hosting is MIT licensed. Third-party software in the image and its base image are subject to their own licenses.

You are responsible for complying with the end user license agreement and the terms of the game and of its dedicated server. Depending on the game, you need to own a legitimate copy of it, accept the publisher's terms or hold a separate license to run a server, and some uses (for example commercial hosting) may be restricted. The image grants no rights to the game. The tooling is provided "as is", without warranty of any kind ([LICENSE](https://github.com/IPS-Hosting/game-images/blob/main/LICENSE)).
