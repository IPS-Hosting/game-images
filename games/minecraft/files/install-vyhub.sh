# The plugin of VyHub for Paper and its forks. In a subshell: a problem with it never stops the start.
(
  # renovate: datasource=github-releases depName=matbyte-com/vyhub-minecraft
  version=3.0.0
  # Of VyHub-Bukkit-<version>.jar, by hand with every version.
  sha256=af81871be6e6b5c9073b5197ec38c3059ec831be4b65f71d9dfd03cf7f3a427f
  # Only this file is ours. A plugin that the customer installed is never touched.
  jar=plugins/ips-vyhub-$version.jar

  for old in plugins/ips-vyhub-*.jar plugins/.ips-vyhub.part; do
    if [ "${VYHUB:-}" != 1 ] || [ "$old" != "$jar" ]; then
      rm -f "$old"
    fi
  done
  if [ "${VYHUB:-}" != 1 ] || [ -e "$jar" ]; then
    exit 0
  fi
  for own in plugins/[Vv]y[Hh]ub*.jar; do
    if [ -e "$own" ]; then
      echo "[vyhub] The plugin is already installed: $own"
      exit 0
    fi
  done
  mkdir -p plugins &&
    curl -fsSL --retry 3 --max-time 120 -o plugins/.ips-vyhub.part \
      "https://github.com/matbyte-com/vyhub-minecraft/releases/download/$version/VyHub-Bukkit-$version.jar" &&
    echo "$sha256  plugins/.ips-vyhub.part" | sha256sum -c - >/dev/null &&
    mv -f plugins/.ips-vyhub.part "$jar" &&
    echo "[vyhub] Installed the VyHub plugin $version." && exit 0
  rm -f plugins/.ips-vyhub.part
  echo "[vyhub] Warning: the VyHub plugin could not be installed."
) || true
unset VYHUB
