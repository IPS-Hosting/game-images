./7DaysToDieServer.x86_64 -configfile=sdtdserver.xml -quit -batchmode -nographics -dedicated \
  -logfile - &
server=$!
trap 'kill -TERM "$server" 2>/dev/null' TERM INT
exec 3<&0
until nc -z 127.0.0.1 8081 2>/dev/null; do
  kill -0 "$server" 2>/dev/null || break
  sleep 2
done
nc 127.0.0.1 8081 <&3 2>/dev/null | sed -u -e 's/\r$//' -e '/^20[0-9][0-9]-[0-9][0-9]-[0-9][0-9]T/d' -e '/^\*\*\*/d' -e '/^$/d' &
status=0
wait "$server" || status=$?
while kill -0 "$server" 2>/dev/null; do wait "$server" || status=$?; done
exit "$status"
