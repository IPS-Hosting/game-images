set -eu
cd "$HOME"
downloader=hytale-launcher/hytale-downloader-linux-amd64
fetch_downloader() {
  curl -fsSL -o hytale-downloader.zip https://downloader.hytale.com/hytale-downloader.zip
  unzip -o -d hytale-launcher hytale-downloader.zip hytale-downloader-linux-amd64
  rm hytale-downloader.zip
}
mkdir -p hytale-launcher
if [ ! -f "$downloader" ]; then
  echo "Downloading the Hytale downloader"
  fetch_downloader
elif "$downloader" -check-update 2>&1 | tee /dev/stderr | grep -q "new version.*is available"; then
  echo "Updating the Hytale downloader"
  fetch_downloader
fi
current=""
if [ -f Server/HytaleServer.jar ]; then
  current=$(java -XX:AOTCache=Server/HytaleServer.aot -jar Server/HytaleServer.jar --version 2>&1 | grep -oE "[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9]+)?" | head -n1 || true)
fi
# Without credentials, -print-version already asks for the device login on stdout, which the command
# substitution would hide: then the download below shows the login URL and code.
credentials="$HOME/.hytale-downloader-credentials.json"
latest=""
if [ -f "$credentials" ]; then
  latest=$("$downloader" -credentials-path "$credentials" -print-version -patchline "$PATCHLINE" 2>/dev/null || true)
fi
if [ -n "$current" ] && { [ -z "$latest" ] || [ "$current" = "$latest" ]; }; then
  echo "Hytale server ${current} is up to date"
  exit 0
fi
echo "Installing Hytale server ${latest:-(latest)} (${PATCHLINE})"
"$downloader" -credentials-path "$credentials" -download-path "$HOME/$PATCHLINE.zip" -patchline "$PATCHLINE"
unzip -o "$PATCHLINE.zip"
rm "$PATCHLINE.zip"
