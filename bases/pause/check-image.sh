#!/bin/sh
# Contract of ipshosting/pause, run by the bases workflow on the runner, because the image has no shell:
#
#   bases/pause/check-image.sh <image>
#
# ENGINE is the container engine (default podman), ENGINE_OPTS extra options of the run (e.g. limits).
set -eu
image=$1
engine=${ENGINE:-podman}

test "$("$engine" image inspect --format '{{json .Config.Entrypoint}}' "$image")" = '["/pause"]'
test "$("$engine" image inspect --format '{{.Config.User}}' "$image")" = 65534:65534

# Started like ipsd starts it: read-only root, another user, no capabilities.
# shellcheck disable=SC2086 # ENGINE_OPTS is a list of options
id=$("$engine" run -d --read-only --user 4711:4711 --cap-drop ALL --security-opt no-new-privileges ${ENGINE_OPTS:-} "$image")
trap '"$engine" rm -f "$id" >/dev/null 2>&1 || true' EXIT
sleep 2
test "$("$engine" inspect --format '{{.State.Running}}' "$id")" = true

# SIGTERM ends it at once with exit code 0. Within the stop timeout of 20 s it would only be killed if it ignored
# the signal (exit code 137).
start=$(date +%s)
"$engine" stop -t 20 "$id" >/dev/null
test $(($(date +%s) - start)) -lt 10
test "$("$engine" inspect --format '{{.State.ExitCode}}' "$id")" = 0
echo "ipshosting/pause: contract ok"
