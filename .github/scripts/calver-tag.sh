#!/bin/sh
# Prints the next free CalVer build tag of a Docker Hub repository: YYYY.MM.DD (UTC), or
# YYYY.MM.DD.N for the N-th further build on the same day. Build tags are never overwritten;
# definitions pin them by digest (cartridge SPEC §3.1).
#   calver-tag.sh ipshosting/game-valheim
set -eu
repository=$1
base=$(date -u +%Y.%m.%d)
tag=$base
n=0
while :; do
	status=$(curl -sS -o /dev/null -w '%{http_code}' "https://hub.docker.com/v2/namespaces/${repository%%/*}/repositories/${repository#*/}/tags/$tag")
	case "$status" in
	404) break ;;
	200) n=$((n + 1)); tag="$base.$n" ;;
	*) echo "calver-tag: Docker Hub answered $status for $repository:$tag" >&2; exit 1 ;;
	esac
done
echo "$tag"
