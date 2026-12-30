# The server answers the A2S query only while it is listed on Steam (ListOnSteam), which the defaults of the game
# turn off. A missing ServerHostSettings.json is therefore created from the defaults of the installed game with
# ListOnSteam true, fresh at every start; an existing file belongs to the customer and is never changed.
settings=data/Settings/ServerHostSettings.json
defaults=VRisingServer_Data/StreamingAssets/Settings/ServerHostSettings.json
# A symlink (also a dangling one) is the customer's, too. A failure aborts the start, like a failing hook.
if [ ! -e "$settings" ] && [ ! -L "$settings" ] && [ -f "$defaults" ]; then
  tmp=
  mkdir -p data/Settings &&
    tmp=$(mktemp data/Settings/.ServerHostSettings.XXXXXX) &&
    sed 's/"ListOnSteam":[[:space:]]*false/"ListOnSteam": true/' "$defaults" > "$tmp" &&
    mv "$tmp" "$settings" || {
    [ -n "$tmp" ] && rm -f "$tmp"
    echo "cannot create $settings" >&2
    exit 1
  }
fi
set -- -persistentDataPath ./data -address 0.0.0.0 -gamePort "$GAME_PORT" -queryPort "$QUERY_PORT"
[ -n "$SAVE_NAME" ] && set -- "$@" -saveName "$SAVE_NAME"
[ -n "$SERVER_NAME" ] && set -- "$@" -serverName "$SERVER_NAME"
[ -n "$MAX_CONNECTED_USERS" ] && set -- "$@" -maxConnectedUsers "$MAX_CONNECTED_USERS"
[ -n "$MAX_CONNECTED_ADMINS" ] && set -- "$@" -maxConnectedAdmins "$MAX_CONNECTED_ADMINS"
xvfb-run -a wine VRisingServer.exe "$@" &
server=$!
stop=0
# The first stop starts a forwarder in the background: it sends SIGINT to the server process as soon as it exists
# (Wine may still be starting it) and gives up when the launcher has exited. So no stop is lost between checks.
forward() {
  [ "$stop" = 1 ] && return
  stop=1
  (
    until pkill -INT -f '^Z:.*VRisingServer\.exe'; do
      kill -0 "$server" 2>/dev/null || exit 0
      sleep 1
    done
  ) &
}
trap forward INT TERM
while :; do
  wait "$server"
  status=$?
  if ! kill -0 "$server" 2>/dev/null; then
    # A wait that the trap interrupted (status > 128) has not collected the exit status yet.
    if [ "$status" -gt 128 ]; then
      wait "$server"
      again=$?
      [ "$again" != 127 ] && status=$again
    fi
    exit "$status"
  fi
done
