set -eu
cd "$IPS_DATA_PATH"
# A start waits for this and can not be cancelled: short limits when a site does not answer.
lookup() { curl -fsSL --proto '=https' --retry 1 --connect-timeout 5 --max-time 15 "$@"; }
fetch() { curl -fsSL --proto '=https' --retry 1 --connect-timeout 10 --speed-limit 51200 --speed-time 30 --max-time 600 "$@"; }
fail() { echo "$1" >&2; exit 1; }
# The files of the installed version and their checksums, written after everything is in place.
manifest=.ips-server-files
installed() { [ "$(head -n 1 "$manifest" 2>/dev/null)" = "# $1" ] && sha256sum --status -c "$manifest" 2>/dev/null; }
tmp=.ips-update
trap 'rm -rf "$tmp"' EXIT
rm -rf "$tmp"
mkdir -p "$tmp/new"
file=$(lookup https://terraria.org/api/get/dedicated-servers-names | jq -r '.[0] // empty')
version=${file#terraria-server-}
version=${version%.zip}
case "$version" in '' | *[!0-9]*) fail "The newest version could not be determined." ;; esac
if installed "$version"; then
  echo "Terraria server $version is up to date"
  exit 0
fi
echo "Downloading Terraria server $version"
fetch -o "$tmp/server.zip" "https://terraria.org/api/download/pc-dedicated-server/terraria-server-$version.zip"
unzip -q "$tmp/server.zip" "$version/Linux/*" -d "$tmp/new"
[ -f "$tmp/new/$version/Linux/TerrariaServer.bin.x86_64" ] || fail "The download does not contain the server."
{ echo "# $version"; (cd "$tmp/new" && find . -type f -exec sha256sum {} +) | sed "s#  \./#  server/#"; } > "$tmp/files"
rm -f "$manifest"
mkdir -p server
# Bans of servers whose banlist was among the server files.
if [ ! -f banlist.txt ]; then
  for old in server/[0-9]*/Linux/banlist.txt; do
    [ ! -f "$old" ] || cp "$old" banlist.txt
  done
fi
rm -rf server/[0-9]*
mv "$tmp/new/$version" "server/$version"
mv "$tmp/files" "$manifest"
echo "Installed Terraria server $version"
