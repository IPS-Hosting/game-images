env --default-signal=INT ./ArmaReforgerServer -gproj ./addons/data/ArmaReforger.gproj -config ./config.json \
  -profile ./profile -addonTempDir ./tmp -backendlog -nothrow -listScenarios -maxFPS "$MAX_FPS" &
server=$!
saved=0
stop_server() {
  kill -INT "$server" 2>/dev/null
  log="$(ls -td profile/logs/logs_*/ 2>/dev/null | head -n 1)console.log"
  i=0
  while kill -0 "$server" 2>/dev/null && [ "$i" -lt 70 ]; do
    if grep -q 'Replication finished' "$log" 2>/dev/null; then
      j=0
      while kill -0 "$server" 2>/dev/null && [ "$j" -lt 10 ]; do sleep 1; j=$((j + 1)); done
      if kill -0 "$server" 2>/dev/null; then
        echo "The server hangs after its save, ending it." >&2
        kill -KILL "$server" 2>/dev/null
        saved=1
      fi
      return
    fi
    sleep 1; i=$((i + 1))
  done
}
trap stop_server INT TERM
status=0
while :; do
  wait "$server"; status=$?
  kill -0 "$server" 2>/dev/null || break # wait was interrupted by the trap
done
if [ "$saved" = 1 ]; then exit 0; fi
exit "$status"
