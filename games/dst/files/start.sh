set -- -persistent_storage_root "$HOME/DoNotStarveTogether" -conf_dir config -cluster server
caves=
if [ "$CAVES" = "1" ]; then
  fifo=/tmp/dst-caves.stdin
  rm -f "$fifo"
  mkfifo "$fifo"
  ./dontstarve_dedicated_server_nullrenderer_x64 "$@" -shard Caves <"$fifo" &
  caves=$!
  exec 4>"$fifo"
fi
exec 3<&0
./dontstarve_dedicated_server_nullrenderer_x64 "$@" -shard Master <&3 &
master=$!
trap 'kill -TERM "$master" $caves 2>/dev/null' TERM INT
status=0
wait "$master" || status=$?
while kill -0 "$master" 2>/dev/null; do wait "$master" || status=$?; done
if [ -n "$caves" ]; then
  echo 'c_shutdown()' >&4 2>/dev/null
  wait "$caves" || true
  while kill -0 "$caves" 2>/dev/null; do wait "$caves" || true; done
fi
exit "$status"
