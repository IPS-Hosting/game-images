Xvfb :99 -screen 0 1024x768x16 -nolisten tcp >/dev/null 2>&1 &
i=0
while [ ! -e /tmp/.X11-unix/X99 ] && [ "$i" -lt 50 ]; do sleep 0.1; i=$((i + 1)); done

game_pids() {
  for p in /proc/[0-9]*; do
    argv0=$(tr '\0' '\n' 2>/dev/null < "$p/cmdline" | head -n 1)
    case "$argv0" in
      *steam.exe*) ;;
      *enshrouded_server.exe*) echo "${p#/proc/}" ;;
    esac
  done
}
trap 'for pid in $(game_pids); do kill -INT "$pid" 2>/dev/null; done' INT TERM

mkdir -p logs
proton run ./enshrouded_server.exe &
launcher=$!
tail -c0 -F logs/enshrouded_server.log --pid="$launcher" 2>/dev/null &

status=0
while :; do
  wait "$launcher"; status=$?
  kill -0 "$launcher" 2>/dev/null || break
done
while [ -n "$(game_pids)" ]; do sleep 1; done
exit "$status"
