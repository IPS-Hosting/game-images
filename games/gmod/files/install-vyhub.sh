set -u
# renovate: datasource=github-releases depName=matbyte-com/vyhub-gmod
version=4.0.0
# Of vyhub-gmod-<version>.zip, by hand with every version.
sha256=c473a000ef82a8cd987b9a0806dd063fe30a708052989241f1a880432622bbb5
addons=garrysmod/addons
dir=$addons/vyhub-gmod
# Only a directory with this file is ours. An addon that the customer installed is never touched.
marker=$dir/.ips-hosting
# The customer can change the texts and chat commands of the addon: they stay when it is updated or switched off.
config=lua/vyhub/config
kept=garrysmod/.vyhub-config

if [ "${VYHUB:-}" != 1 ]; then
  if [ -f "$marker" ]; then
    if [ -d "$dir/$config" ]; then
      rm -rf "$kept" && mv "$dir/$config" "$kept"
    fi
    rm -rf "$dir" || echo "Warning: the VyHub addon could not be removed: $dir"
  fi
  exit 0
fi

if [ "$(cat "$marker" 2>/dev/null)" = "$version" ]; then
  exit 0
fi
for loader in "$addons"/*/lua/autorun/vyhub_load.lua; do
  if [ -e "$loader" ] && [ ! -f "$marker" ]; then
    echo "The VyHub addon is already installed: $loader"
    exit 0
  fi
done

install_vyhub() {
  mkdir -p "$addons" "$tmp" &&
    curl -fsSL --connect-timeout 10 --max-time 60 --retry 1 -o "$tmp/vyhub.zip" \
      "https://github.com/matbyte-com/vyhub-gmod/releases/download/$version/vyhub-gmod-$version.zip" &&
    echo "$sha256  $tmp/vyhub.zip" | sha256sum -c - >/dev/null &&
    unzip -q "$tmp/vyhub.zip" -d "$tmp" || return 1
  # Over the new files, so that files that a version adds are there as well.
  for old in "$kept" "$dir/$config"; do
    if [ -d "$old" ]; then
      cp -R "$old/." "$tmp/vyhub-gmod/$config/" || return 1
    fi
  done
  echo "$version" > "$tmp/vyhub-gmod/.ips-hosting" && rm -rf "$dir" && mv "$tmp/vyhub-gmod" "$dir" && rm -rf "$kept"
}

# In the addons' own file system, so that the move is one step. The game ignores it: it is no addon.
tmp=garrysmod/.vyhub-download
rm -rf "$tmp"
if install_vyhub; then
  echo "Installed the VyHub addon $version."
else
  echo "Warning: the VyHub addon could not be installed."
fi
rm -rf "$tmp"
