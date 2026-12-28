set -u
dir=garrysmod/addons/ips_helper/lua/autorun/server
file=$dir/ips_helper.lua

if [ "$HELPER_ADDON" != 1 ]; then
  if [ -e "$file" ] || [ -L "$file" ]; then
    rm -f "$file" || echo "Warning: the helper addon could not be removed: $file"
  fi
  # Removes only empty directories.
  if [ -d "$dir" ]; then
    (cd garrysmod/addons && rmdir -p ips_helper/lua/autorun/server 2>/dev/null) || true
  fi
  exit 0
fi

write_addon() {
  mkdir -p "$dir" && cat > "$file.tmp" || return 1
  if cmp -s "$file.tmp" "$file"; then
    rm -f "$file.tmp"
  else
    mv -f "$file.tmp" "$file"
  fi
}
