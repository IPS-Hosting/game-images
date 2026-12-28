set -f
if [ "$ADMINS" != "" ] && [ "$ADMINS" != "[]" ]; then
  mkdir -p config
  current='[]'
  if [ -s config/users.json ]; then
    current=$(perl -0777 -pe 's{/\*.*?\*/}{}gs; s{^\s*//[^\n]*}{}mg' config/users.json | jq -c '.' 2>/dev/null) || current=
  fi
  if [ -z "$current" ]; then
    echo "config/users.json is not valid JSON: the admins of the settings were not added" >&2
  else
    jq -n --argjson current "$current" --argjson admins "$ADMINS" --argjson claims "${ADMIN_CLAIMS:-[]}" '
      ($current | map(select(.SteamId != "00000000000000000"))) as $kept
      | ($kept | map(.SteamId | tostring)) as $known
      | $kept + [$admins[] | select(test("^[0-9]{17}$") and (. as $id | $known | index($id) | not))
          | {SteamId: ., Claims: $claims, Name: "Admin"}]' > config/users.json.tmp \
      && mv config/users.json.tmp config/users.json
  fi
fi
set -- -nooverlay +game "$GAME"
if [ -n "$MAP" ]; then set -- "$@" "$MAP"; fi
set -- "$@" +hostname "$NAME" +port "$GAME_PORT" +net_query_port "$QUERY_PORT"
if [ -n "$PASSWORD" ]; then set -- "$@" +sv_password "$PASSWORD"; fi
if [ -n "$GSLT" ]; then set -- "$@" +net_game_server_token "$GSLT"; fi
if [ -n "$WORKSHOP_COLLECTION" ]; then set -- "$@" +host_workshop_collection "$WORKSHOP_COLLECTION"; fi
# Additional arguments, separated by blanks (no quoting); set -f keeps * and ? literal.
# shellcheck disable=SC2086
set -- "$@" $EXTRA_ARGS
exec ./sbox-server "$@"
