#!/bin/sh
# Builds one standalone image (cartridge SPEC §10) from a matrix entry of `cartridge images plan` and tags it with all
# its tags. Run from the repository root; used by .github/workflows/images.yml and for local builds:
#
#   (cd cartridge && go run ./cmd/cartridge images plan -root .. -all -only terraria) | jq -c '.[0]' > /tmp/entry.json
#   .github/scripts/build-image.sh /tmp/entry.json
#
# podman like the installer workflow. Only the installer image needs it (BuildKit breaks its steamcmd bootstrap);
# the standalone images copy steamcmd from the installer, so docker build works for them too.
set -eu
entry=$(cat "$1")
field() { printf '%s' "$entry" | jq -r ".$1"; }

short=$(field short)
image=docker.io/$(field image)
base=$(field base)
context=$(field context)

if [ -n "$context" ]; then
	base=localhost/cartridge-base-$short:build
	podman build -t "$base" "$context"
else
	podman pull -q "$base" >/dev/null
fi

# The entrypoint of the standalone image is the cartridge runner; definitions without a command run the command of the base.
mkdir -p .build
podman image inspect "$base" | jq -c '.[0].Config | ((.Entrypoint // []) + (.Cmd // []))' > .build/base-command.json

steamcmd=0
[ "$(field steamcmd)" = true ] && steamcmd=1

set --
for tag in $(printf '%s' "$entry" | jq -r '.tags[]'); do
	set -- "$@" -t "$image:$tag"
done
podman build -f cartridge/image/Dockerfile \
	--build-arg BASE="$base" \
	--build-arg SHORT="$short" \
	--build-arg VARIANT="$(field variant)" \
	--build-arg STEAMCMD="$steamcmd" \
	--build-arg INSTALLER="$(field installer)" \
	--build-arg FINGERPRINT="$(field fingerprint)" \
	--build-arg BASE_COMMAND="$(cat .build/base-command.json)" \
	"$@" .
