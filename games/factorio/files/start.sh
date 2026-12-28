if grep -q '"' server-adminlist.setting.json 2>/dev/null; then
  admins=$( { grep -o '"[^"\\]*"' server-adminlist.json 2>/dev/null; grep -o '"[^"\\]*"' server-adminlist.setting.json; } \
    | awk '!seen[tolower($0)]++' | paste -sd, -)
  if [ -n "$admins" ]; then
    printf '[%s]\n' "$admins" > server-adminlist.json.tmp && mv server-adminlist.json.tmp server-adminlist.json
  fi
fi
if [ ! -f "saves/$SAVE.zip" ]; then
  ./bin/x64/factorio --create "saves/$SAVE.zip" \
    --map-gen-settings data/map-gen-settings.json --map-settings data/map-settings.json || exit 1
fi
exec ./bin/x64/factorio --port "$GAME_PORT" --server-settings data/server-settings.json \
  --start-server "saves/$SAVE.zip"
