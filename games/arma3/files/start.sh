mkdir -p mods keys
# Linux servers need lowercase mod files (https://community.bistudio.com/wiki/Arma_3_Dedicated_Server#Case_sensitivity_.26_Mods).
find -L mods -depth -exec rename -f 's/(.*)\/([^\/]*)/$1\/\L$2/' {} +
find mods -mindepth 1 -maxdepth 1 -type d -exec rename -f 's/\s/_/g' {} +
if [ "$EXTRACT_MOD_KEYS" = "1" ]; then
  find -L mods -type f -name '*.bikey' -exec cp -f {} keys/ \;
fi
BIN=./arma3server
if [ "$USE_X64" = "1" ]; then BIN=./arma3server_x64; fi
set -- -ip=0.0.0.0 -port="$GAME_PORT" -name="$PROFILE" -cfg="$BASIC_CFG" -config="$SERVER_CFG" \
  -bepath="$HOME/battleye" -mod="$MODS" -serverMod="$SERVER_MODS" -limitFPS="$LIMIT_FPS"
if [ "$AUTO_INIT" = "1" ]; then set -- "$@" -autoInit; fi
if [ "$LOAD_MISSION_TO_MEMORY" = "1" ]; then set -- "$@" -loadMissionToMemory; fi
exec "$BIN" "$@"
