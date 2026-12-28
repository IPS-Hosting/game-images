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
versions() { lookup -o "$tmp/versions.json" https://api.vintagestory.at/stable.json; }
if [ "$VERSION" = LATEST ]; then
  versions
  VERSION=$(jq -r '[to_entries[] | select(.value.linuxserver.latest == 1) | .key][0] // empty' "$tmp/versions.json")
  [ -n "$VERSION" ] || fail "The newest stable version could not be determined."
fi
if installed "$VERSION"; then
  echo "Vintage Story $VERSION is up to date"
  exit 0
fi
[ -f "$tmp/versions.json" ] || versions
url=$(jq -r --arg v "$VERSION" '.[$v].linuxserver.urls.cdn // empty' "$tmp/versions.json")
md5=$(jq -r --arg v "$VERSION" '.[$v].linuxserver.md5 // empty' "$tmp/versions.json")
[ -n "$url" ] && [ -n "$md5" ] || fail "Vintage Story $VERSION is not a stable server version."
echo "Downloading Vintage Story $VERSION"
fetch -o "$tmp/server.tar.gz" "$url"
echo "$md5  $tmp/server.tar.gz" | md5sum -c - >/dev/null || fail "The checksum of the download is wrong."
tar -xzf "$tmp/server.tar.gz" -C "$tmp/new"
dotnet=$(jq -r '.runtimeOptions.framework.version' "$tmp/new/VintagestoryServer.runtimeconfig.json")
[ "${dotnet%%.*}" = 10 ] || fail "Vintage Story $VERSION needs .NET $dotnet, this server runs .NET 10. Please choose another version."
{ echo "# $VERSION"; (cd "$tmp/new" && find . -type f -exec sha256sum {} +); } > "$tmp/files"
rm -f "$manifest"
rm -rf assets Lib
mv "$tmp/new/assets" "$tmp/new/Lib" .
cp -a "$tmp/new/." .
mv "$tmp/files" "$manifest"
echo "Installed Vintage Story $VERSION"
