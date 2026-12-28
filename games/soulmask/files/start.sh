./WS/Binaries/Linux/WSServer-Linux-Shipping WS "$MAP" -server -SILENT -log -UTF8Output -forcepassthrough \
  -MULTIHOME=0.0.0.0 -online=Steam -Port="$GAME_PORT" -QueryPort="$QUERY_PORT" -EchoPort=18888 \
  -SteamServerName="$NAME" -MaxPlayers="$MAX_PLAYERS" -PSW="$PASSWORD" -adminpsw="$ADMIN_PASSWORD" \
  -saving="$SAVE_INTERVAL" -backup="$BACKUP_INTERVAL" "$MODE" &
server=$!
trap 'kill -INT "$server" 2>/dev/null' TERM INT
exec 3<&0
until nc -z 127.0.0.1 18888 2>/dev/null; do
  kill -0 "$server" 2>/dev/null || break
  sleep 2
done
# The echo port only takes lines that end with CR LF. Its answers go to the server log.
sed -u 's/$/\r/' <&3 | nc 127.0.0.1 18888 2>/dev/null &
status=0
wait "$server" || status=$?
while kill -0 "$server" 2>/dev/null; do wait "$server" || status=$?; done
exit "$status"
