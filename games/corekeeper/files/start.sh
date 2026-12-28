rm -f GameID.txt
: > CoreKeeperServerLog.txt
Xvfb :99 -screen 0 1x1x24 -nolisten tcp >/dev/null 2>&1 &
xvfb=$!
export DISPLAY=:99
set -- -batchmode -logfile CoreKeeperServerLog.txt -world "$WORLD_INDEX" -worldname "$WORLD_NAME" \
  -worldseed "$WORLD_SEED" -worldmode "$WORLD_MODE" -maxplayers "$MAX_PLAYERS" -port "$GAME_PORT"
if [ -n "$GAME_ID" ]; then set -- "$@" -gameid "$GAME_ID"; fi
./CoreKeeperServer "$@" &
server=$!
tail -n +1 -F CoreKeeperServerLog.txt 2>/dev/null &
log=$!
trap 'kill -TERM "$server" 2>/dev/null' TERM INT
status=0
wait "$server" || status=$?
while kill -0 "$server" 2>/dev/null; do wait "$server" || status=$?; done
kill "$log" "$xvfb" 2>/dev/null
exit "$status"
