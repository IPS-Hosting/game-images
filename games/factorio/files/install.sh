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
if [ "$VERSION" = LATEST ]; then
  VERSION=$(lookup https://factorio.com/api/latest-releases | jq -r '.stable.headless // empty')
  [ -n "$VERSION" ] || fail "The newest stable version could not be determined."
fi
if installed "$VERSION"; then
  echo "Factorio $VERSION is up to date"
  exit 0
fi
lookup -o "$tmp/sums" https://factorio.com/download/sha256sums/
sum=$(awk -v v="$VERSION" '$2 == "factorio-headless_linux_" v ".tar.xz" || $2 == "factorio_headless_x64_" v ".tar.xz" { print $1; exit }' "$tmp/sums")
[ -n "$sum" ] || fail "Factorio $VERSION is not an available server version."
echo "Downloading Factorio $VERSION"
fetch -o "$tmp/server.tar.xz" "https://factorio.com/get-download/$VERSION/headless/linux64"
echo "$sum  $tmp/server.tar.xz" | sha256sum -c - >/dev/null || fail "The checksum of the download is wrong."
tar -xJf "$tmp/server.tar.xz" -C "$tmp/new" --strip-components=1
[ -f "$tmp/new/bin/x64/factorio" ] || fail "The download does not contain the server."
{ echo "# $VERSION"; (cd "$tmp/new" && find . -type f -exec sha256sum {} +); } > "$tmp/files"
rm -f "$manifest"
mkdir -p data
# The mods of the game itself: one that the new version does not have must not stay.
rm -rf bin data/base data/core data/elevated-rails data/quality data/recycler data/space-age
for dir in "$tmp"/new/data/*/; do
  name=$(basename "$dir")
  rm -rf "data/$name"
  mv "$dir" "data/$name"
done
cp -a "$tmp/new/." .
mv "$tmp/files" "$manifest"
echo "Installed Factorio $VERSION"
