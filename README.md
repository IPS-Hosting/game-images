# game-images

Game server docker images for the following games:

- [ARK: Survival Evolved](ark/README.md)
- [ARMA III](arma3/README.md)
- [Eco](eco/README.md)
- [Garry's Mod](gmod/README.md)
- [Hytale](hytale/README.md)
- [Palworld](palworld/README.md)
- [Project: Zomboid](pz/README.md)
- [Rust](rust/README.md)
- [Satisfactory](satisfactory/README.md)
- [SCP: Secret Laboratory](scpsl/README.md)
- [Valheim](valheim/README.md)
- [V Rising](vrising/README.md)

Install stages of the game definitions run in [ipshosting/installer](installer/README.md).

See the README of individual games for more information.

To run Minecraft servers, the following image is recommended: https://github.com/itzg/docker-minecraft-server.

These images are used for [IPS Hosting](https://www.ips-hosting.com/), a german game server hosting provider. However, feel free to use them for your own needs.

# Game definitions

`games/<short>/game.yaml` describes a game completely: image, install, start, config files,
ports, settings, query and requirements. Adding a game means adding one definition, without
changes to the platform. The format is specified in [gamedef/SPEC.md](gamedef/SPEC.md); the
Go module in [gamedef/](gamedef/) validates and renders definitions:

```sh
cd gamedef
go test ./...
go run ./cmd/gamedef validate -root ..
go run ./cmd/gamedef render -set name="My server" ../games/valheim/game.yaml
```

Definitions imported from other catalogs (e.g. Pelican eggs, MIT) record their origin in
`source`.

# Input sanitization

All the images, expect the given user input (e.g. command line arguments and environment variables) to be safe and already sanitized.

## Building and Versioning

Images are built only when they change: on a push to the main branch that touches the image directory (including Renovate updates of the base image, which is pinned by digest), or manually (`workflow_dispatch`). There is no scheduled rebuild. Every build is pushed with these tags:

- a CalVer build tag `YYYY.MM.DD` (UTC; `YYYY.MM.DD.N` for further builds on the same day). Build tags are never overwritten.
- the major tag `vN` (configured as `VERSION` in the workflow of the image): it moves with every build and is only used by the legacy ipsd engine until all game servers run on game definitions. Raise it for breaking changes.
- `latest`

Game definitions pin every image by tag and digest (`ipshosting/game-valheim:2026.11.30@sha256:…`). Renovate opens the pull request for a new build; after the merge, the API syncs a new definition revision and rolls it out as canary first. A bad build therefore never reaches all servers at once, and a rollback is a revert of the digest. The installer image is pinned the same way in `gamedef` (`DefaultInstallerImage`) and reaches the game hosts with an ipsd release.

PRs are welcome!
