if [ -d BepInEx ]; then
  export DOORSTOP_ENABLED=1
  export DOORSTOP_TARGET_ASSEMBLY="$HOME/BepInEx/core/BepInEx.Preloader.dll"
  export DOORSTOP_ENABLE=TRUE
  export DOORSTOP_INVOKE_DLL_PATH="$HOME/BepInEx/core/BepInEx.Preloader.dll"
  if [ -d unstripped_corlib ]; then
    export DOORSTOP_CORLIB_OVERRIDE_PATH="$HOME/unstripped_corlib"
  fi
  export LD_LIBRARY_PATH="$HOME/doorstop_libs${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
  export LD_PRELOAD="libdoorstop_x64.so${LD_PRELOAD:+:$LD_PRELOAD}"
fi
export LD_LIBRARY_PATH="$HOME/linux64${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
export SteamAppId=892970
set -- -nographics -batchmode -port "$GAME_PORT" -name "$NAME" -world "$WORLD" \
  -password "$PASSWORD" -savedir "$HOME/data" -public "$PUBLIC" \
  -saveinterval "$SAVEINTERVAL" -backups "$BACKUPS" -backupshort "$BACKUPSHORT" -backuplong "$BACKUPLONG"
if [ "$CROSSPLAY" = "1" ]; then set -- "$@" -crossplay; fi
# Restores of older backups left the binary without its executable bit (0600), and steamcmd validate does not
# restore modes: set it before every start.
chmod u+x ./valheim_server.x86_64
exec ./valheim_server.x86_64 "$@"
