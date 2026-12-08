# ipshosting/pause

PID 1 of the pod of a game server of [IPS Hosting](https://www.ips-hosting.com/). The platform runs every game server
as a pod of containers:

- the infra container (this image) owns the network namespace (ports, DNS) and the PID namespace;
- the game container and the on-demand workspace container ([ipshosting/workspace](../workspace/README.md)) join both
  namespaces.

`pause` collects every orphan of the PID namespace, so zombies never fill the PID limit of the pod, and exits with
exit code 0 on SIGTERM or SIGINT. It ignores its arguments.

The image contains only the static binary `/pause` (source: [tools/cmd/pause](../../tools/cmd/pause/main.go)). Its user
is `nobody` (65534); the platform runs it as the user of the game server, with a read-only root filesystem and no
capabilities. Like the game images, it is built for `linux/amd64` only. Every build gets a CalVer tag
(`YYYY.MM.DD[.N]`, never overwritten) and moves `latest`; the platform pins a CalVer tag with its digest.

## Build

From the repository root, with the Go module `tools/` as the named build context `tools`:

```sh
docker build --build-context tools=tools -t ipshosting/pause:dev bases/pause/   # or podman build
ENGINE=docker bases/pause/check-image.sh ipshosting/pause:dev
```
