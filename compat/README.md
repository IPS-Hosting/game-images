# Compatibility with the oldest ipsd

ipsd parses the definition revisions that the platform hands out with the `cartridge` module it was built with (the
version in its `go.mod`). A daemon rejects a definition that its module cannot parse, and the game server runs with its
last-known-good revision, or does not start without one (SPEC §3.1). From the release with Compat parsing on, a daemon
only warns about unknown fields and raised size limits; older daemons do not.

This module parses every `games/*/game.yaml` with the module of the **oldest ipsd that still runs on a host** (IPS
Hosting machines and BYOS machines), the way that daemon does: Compat parsing, and for a definition with warnings the
render with default values that ipsd needs before it takes such a revision. CI runs `go -C compat run .
../games/*/game.yaml`; fields and sizes the daemon ignores are warnings, everything it rejects is an error. Since ipsd
2.31 (cartridge f632bcea) every daemon parses with Compat; before, daemons parsed strictly.

- `go.mod` pins that module version: the same `github.com/ips-hosting/game-images/cartridge` version as `go.mod` of that
  ipsd release. When the oldest ipsd in use changes, set the version of its `go.mod` here
  (`go -C compat get github.com/ips-hosting/game-images/cartridge@<version> && go -C compat mod tidy`).
- `accepted.txt` lists games whose definitions the oldest ipsd rejects on purpose, with the reason. Hosts with that ipsd
  keep running these games with their last-known-good revision. The check warns for them and reminds to remove a game
  that parses again.
