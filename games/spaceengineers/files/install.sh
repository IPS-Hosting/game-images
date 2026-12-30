set -eu
mkdir -p "$WINEPREFIX"
Xvfb :98 -screen 0 1024x768x16 -nolisten tcp >/dev/null 2>&1 &
xvfb=$!
export DISPLAY=:98
# mscoree/mshtml disabled while the prefix is created: otherwise wineboot opens the "install
# Wine Mono" dialog on the Xvfb display and waits forever (wine-mono is installed below).
WINEDLLOVERRIDES="mscoree=;mshtml=;winemenubuilder.exe=d" wineboot --init
wineserver -w
if [ ! -d "$WINEPREFIX/drive_c/windows/mono" ]; then
  wine msiexec /i "$IPS_DATA_PATH/.ips-defaults/wine-mono.msi" /qn /norestart
fi
for trick in $TRICKS; do
  winetricks -q "$trick"
done
wineserver -w
kill "$xvfb" 2>/dev/null || true
rm -rf "$XDG_CACHE_HOME" "$IPS_DATA_PATH/.ips-defaults/wine-mono.msi"
