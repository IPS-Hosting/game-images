set -eu
cd "$IPS_DATA_PATH"
for bits in 32 64; do
  if [ ! -f ".steam/sdk$bits/steamclient.so" ]; then
    mkdir -p ".steam/sdk$bits"
    cp "$STEAMCMD_DIR/linux$bits/steamclient.so" ".steam/sdk$bits/steamclient.so"
  fi
done
dir=Engine/Binaries/ThirdParty/SteamCMD/Linux
mkdir -p "$dir"
if [ ! -f "$dir/steamcmd.sh" ]; then
  curl -fsSL https://steamcdn-a.akamaihd.net/client/installer/steamcmd_linux.tar.gz | tar -xz -C "$dir"
fi
