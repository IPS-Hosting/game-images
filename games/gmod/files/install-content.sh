set -eu
cd "$IPS_DATA_PATH"

for bits in 32 64; do
  if [ ! -f ".steam/sdk$bits/steamclient.so" ]; then
    mkdir -p ".steam/sdk$bits"
    cp "$STEAMCMD_DIR/linux$bits/steamclient.so" ".steam/sdk$bits/steamclient.so"
  fi
done

content=.ips-hosting/content
if [ ! -d "$content/cstrike" ]; then
  rm -rf "$content/raw" "$content/cstrike.tmp"
  mkdir -p "$content/raw" "$content/cstrike.tmp"
  steamcmd +force_install_dir "$IPS_DATA_PATH/$content/raw" +login anonymous +app_update 232330 validate +quit
  (cd "$content/raw/cstrike" && find . -type f -name '*.vpk*') | while IFS= read -r file; do
    mkdir -p "$content/cstrike.tmp/$(dirname "$file")"
    mv "$content/raw/cstrike/$file" "$content/cstrike.tmp/$file"
  done
  mv "$content/cstrike.tmp" "$content/cstrike"
  rm -rf "$content/raw"
fi
