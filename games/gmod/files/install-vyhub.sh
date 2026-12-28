set -u
# renovate: datasource=github-releases depName=matbyte-com/vyhub-gmod
version=4.0.0
# Of vyhub-gmod-<version>.zip, by hand with every version.
sha256=c473a000ef82a8cd987b9a0806dd063fe30a708052989241f1a880432622bbb5
addons=garrysmod/addons
dir=$addons/vyhub-gmod
# Only a directory with this file is ours. An addon that the customer installed is never touched.
marker=$dir/.ips-hosting

if [ "${VYHUB:-}" != 1 ]; then
  if [ -f "$marker" ]; then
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
    curl -fsSL --retry 3 --max-time 120 -o "$tmp/vyhub.zip" \
      "https://github.com/matbyte-com/vyhub-gmod/releases/download/$version/vyhub-gmod-$version.zip" &&
    echo "$sha256  $tmp/vyhub.zip" | sha256sum -c - >/dev/null &&
    unzip -q "$tmp/vyhub.zip" -d "$tmp" || return 1
  # The customer can change the texts and chat commands in lua/vyhub/config: they stay when the version changes.
  if [ -d "$dir/lua/vyhub/config" ]; then
    rm -rf "$tmp/vyhub-gmod/lua/vyhub/config" && cp -R "$dir/lua/vyhub/config" "$tmp/vyhub-gmod/lua/vyhub/config" || return 1
  fi
  echo "$version" > "$tmp/vyhub-gmod/.ips-hosting" && rm -rf "$dir" && mv "$tmp/vyhub-gmod" "$dir"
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
