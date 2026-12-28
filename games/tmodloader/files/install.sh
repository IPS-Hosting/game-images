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
# The redirect names the newest stable release. The API of GitHub only allows a few requests per hour and address,
# so its checksum is checked when it answers.
tag=$(lookup -o /dev/null -w '%{url_effective}' https://github.com/tModLoader/tModLoader/releases/latest)
tag=${tag##*/}
case "$tag" in v[0-9]*) ;; *) fail "The newest release could not be determined." ;; esac
if installed "$tag"; then
  echo "tModLoader $tag is up to date"
  exit 0
fi
echo "Downloading tModLoader $tag"
fetch -o "$tmp/server.zip" "https://github.com/tModLoader/tModLoader/releases/download/$tag/tModLoader.zip"
sum=$(curl -fsSL --max-time 20 "https://api.github.com/repos/tModLoader/tModLoader/releases/tags/$tag" 2>/dev/null \
  | jq -r '.assets[] | select(.name == "tModLoader.zip") | .digest // empty' 2>/dev/null) || sum=
if [ -n "$sum" ]; then
  echo "${sum#sha256:}  $tmp/server.zip" | sha256sum -c - >/dev/null || fail "The checksum of the download is wrong."
else
  echo "GitHub did not return a checksum, only the archive itself is checked"
fi
unzip -q "$tmp/server.zip" -d "$tmp/new"
dotnet=$(jq -r '.runtimeOptions.framework.version' "$tmp/new/tModLoader.runtimeconfig.json")
[ "${dotnet%%.*}" = 8 ] || fail "tModLoader $tag needs .NET $dotnet, this server runs .NET 8. Please contact the support."
{ echo "# $tag"; (cd "$tmp/new" && find . -type f -exec sha256sum {} +) | sed "s#  \./#  server/#"; } > "$tmp/files"
rm -f "$manifest"
mkdir -p server
for dir in "$tmp"/new/*/; do
  name=$(basename "$dir")
  rm -rf "server/$name"
  mv "$dir" "server/$name"
done
cp -a "$tmp/new/." server/
mv "$tmp/files" "$manifest"
echo "Installed tModLoader $tag"
