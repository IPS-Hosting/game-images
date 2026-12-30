set -eu
mkdir -p "$WINEPREFIX"
Xvfb :98 -screen 0 1024x768x16 -nolisten tcp >/dev/null 2>&1 &
xvfb=$!
export DISPLAY=:98
wineboot --init
for trick in $TRICKS; do
  winetricks -q "$trick"
done
wineserver -w
kill "$xvfb" 2>/dev/null || true
rm -rf "$XDG_CACHE_HOME"
