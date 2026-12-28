Xvfb :99 -screen 0 1024x768x16 -nolisten tcp >/dev/null 2>&1 &
i=0
while [ ! -e /tmp/.X11-unix/X99 ] && [ "$i" -lt 50 ]; do sleep 0.1; i=$((i + 1)); done

game_pids() {
  for p in /proc/[0-9]*; do
    argv0=$(tr '\0' '\n' 2>/dev/null < "$p/cmdline" | head -n 1)
    case "$argv0" in
      *steam.exe*) ;;
      *AbioticFactorServer-Win64-Shipping.exe*) echo "${p#/proc/}" ;;
    esac
  done
}
trap 'for pid in $(game_pids); do kill -INT "$pid" 2>/dev/null; done' INT TERM

set -- -log -useperfthreads -NoAsyncLoadingThread \
  -PORT="$GAME_PORT" -QueryPort="$QUERY_PORT" \
  -MaxServerPlayers="$MAX_PLAYERS" -SteamServerName="$SERVER_NAME" \
  -WorldSaveName="$WORLD_SAVE_NAME"
if [ -n "$SERVER_PASSWORD" ]; then set -- "$@" -ServerPassword="$SERVER_PASSWORD"; fi
if [ -n "$ADMIN_PASSWORD" ]; then set -- "$@" -AdminPassword="$ADMIN_PASSWORD"; fi
if [ -n "$PLATFORM_LIMITED" ]; then set -- "$@" -PlatformLimited="$PLATFORM_LIMITED"; fi

log=/home/container/AbioticFactor/Saved/Logs/AbioticFactor.log
mkdir -p "$(dirname "$log")"
proton run ./AbioticFactorServer-Win64-Shipping.exe "$@" &
launcher=$!
tail -c0 -F "$log" --pid="$launcher" 2>/dev/null &

status=0
while :; do
  wait "$launcher"; status=$?
  kill -0 "$launcher" 2>/dev/null || break
done
while [ -n "$(game_pids)" ]; do sleep 1; done
exit "$status"
