if [ ! -f "$WINEPREFIX/system.reg" ]; then
  echo "The Wine prefix is missing. Reinstall the server to recreate it." >&2
  exit 1
fi
Xvfb :99 -screen 0 1024x768x16 -nolisten tcp >/dev/null 2>&1 &
i=0
while [ ! -e /tmp/.X11-unix/X99 ] && [ "$i" -lt 50 ]; do sleep 0.1; i=$((i + 1)); done
game_pids() {
  for p in /proc/[0-9]*; do
    case "$(tr '\0' '\n' 2>/dev/null < "$p/cmdline" | head -n 1)" in
      *SonsOfTheForestDS.exe) echo "${p#/proc/}" ;;
    esac
  done
}
stop_server() {
  if [ -z "$(game_pids)" ]; then
    # The server process does not exist yet: signal the shell again once it does.
    ( i=0; while [ -z "$(game_pids)" ] && [ "$i" -lt 3000 ]; do sleep 0.1; i=$((i + 1)); done; kill -INT $$ ) &
    return
  fi
  for pid in $(game_pids); do kill -INT "$pid" 2>/dev/null; done
}
trap stop_server INT TERM
wine ./SonsOfTheForestDS.exe -userdatapath /home/container/serverconfig \
  -dedicatedserver.IpAddress 0.0.0.0 \
  -dedicatedserver.GamePort "$GAME_PORT" \
  -dedicatedserver.QueryPort "$QUERY_PORT" \
  -dedicatedserver.BlobSyncPort "$BLOBSYNC_PORT" \
  -dedicatedserver.SkipNetworkAccessibilityTest "$SKIP_NETWORK_TEST" \
  -dedicatedserver.LogFilesEnabled true \
  -dedicatedserver.TimestampLogFilenames true &
launcher=$!
status=0
while :; do
  wait "$launcher"; status=$?
  kill -0 "$launcher" 2>/dev/null || break # wait was interrupted by the trap
done
# wine returns when the server exits; wait for every server process anyway, so the container
# does not stop while one is still saving.
while [ -n "$(game_pids)" ]; do sleep 1 & wait $!; done
exit "$status"
