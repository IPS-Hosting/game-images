url="$MAP?listen?MultiHome=0.0.0.0?Port=$GAME_PORT?QueryPort=$QUERY_PORT?RCONPort=$RCON_PORT?RCONEnabled=$RCON_ENABLED?MaxPlayers=$MAX_PLAYERS"
if [ -n "$SESSION_NAME" ]; then url="$url?SessionName=$SESSION_NAME"; fi
url="$url?bRawSockets"
if [ -n "$MODS" ]; then url="$url?GameModIds=$MODS"; fi
if [ -n "$SERVER_PASSWORD" ]; then url="$url?ServerPassword=$SERVER_PASSWORD"; fi
if [ -n "$SERVER_ADMIN_PASSWORD" ]; then url="$url?ServerAdminPassword=$SERVER_ADMIN_PASSWORD"; fi
if [ "$ALLOW_FLYER_CARRY_PVE" = 1 ]; then url="$url?AllowFlyerCarryPvE=true"; fi
set -- -server -automanagedmods
if [ -n "$PUBLIC_IP" ]; then set -- "$@" -crossplay "-PublicIPForEpic=$PUBLIC_IP"; fi
if [ "$SERVER_GAME_LOG" = 1 ]; then set -- "$@" -servergamelog; fi
if [ "$SERVER_GAME_LOG_INCLUDE_TRIBE_LOGS" = 1 ]; then set -- "$@" -servergamelogincludetribelogs; fi
if [ "$FORCE_ALLOW_CAVE_FLYERS" = 1 ]; then set -- "$@" -ForceAllowCaveFlyers; fi
if [ "$NO_BATTLEYE" = 1 ]; then set -- "$@" -NoBattlEye; fi
if [ "$EXCLUSIVE_JOIN" = 1 ]; then set -- "$@" -exclusivejoin; fi
# The server aborts after its save on SIGINT (below): without this limit the kernel writes a
# core dump of several GB, which takes longer than the stop timeout.
ulimit -c 0
exec ./ShooterGameServer "$url" "$@"
