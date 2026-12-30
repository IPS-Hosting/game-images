export GUI=FALSE LOG_TIMESTAMP=true OVERRIDE_SERVER_PROPERTIES=true SERVER_IP=0.0.0.0 ENABLE_QUERY=true
# SPONGEVERSION is a version number (empty: the newest build of the branch); the branch is STABLE.
case "$TYPE" in
  SPONGEVANILLA) export SPONGEBRANCH=STABLE ;;
  GTNH) export GTNH_PACK_VERSION=latest ;;
esac
# Every empty variable is unset: the image writes a set but empty variable as an empty
# server.properties value (e.g. simulation-distance=), which the server cannot parse.
for name in $(env | sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=$/\1/p'); do
  unset "$name"
done
unset name
# CurseForge modpacks with a server pack (installed by the panel): the image unpacks the downloaded server pack
# (TYPE=CURSEFORGE). Without one, the image downloads the modpack itself with the key of the customer
# (AUTO_CURSEFORGE), as before.
if [ "$TYPE" = AUTO_CURSEFORGE ] && [ -n "${MC_CF_SERVER_PACK_DIR:-}" ]; then
  pack=$(find "$MC_CF_SERVER_PACK_DIR" -maxdepth 1 -name '*.zip' 2>/dev/null | sort | head -n 1)
  if [ -n "$pack" ]; then
    export TYPE=CURSEFORGE CF_SERVER_MOD="$PWD/$pack"
    unset CF_API_KEY CF_SLUG CF_PAGE_URL CF_FILE_ID
    echo "[modpack] Starting the server pack $pack."
  else
    echo "[modpack] The server pack was not downloaded; see the messages above."
  fi
  unset pack
fi
unset MC_CF_SERVER_PACK_DIR
# javaVersion AUTO: the image has the Java versions in /opt/java/<major>. The Java is chosen from the Minecraft
# version (Mojang: up to 1.16 Java 8, 1.17 Java 16, 1.18 to 1.20.4 Java 17, 1.20.5 to 1.21 Java 21, from 26.1
# Java 25), for modpacks from the version of the modpack. An unknown version (LATEST, SNAPSHOT, a snapshot id,
# a modpack installed without the modpack page, a custom JAR) gets the newest Java, like LATEST before.
if [ "${MC_JAVA:-}" = AUTO ]; then
  version=${MC_JAVA_FOR_VERSION:-}
  java=25
  reason="the newest Minecraft version"
  case "$TYPE" in
    GTNH) java=21 reason="GT New Horizons" ;;
    *)
      case "$version" in
        1.[0-9] | 1.[0-9][.-]* | 1.1[0-6] | 1.1[0-6][.-]*) java=8 ;;
        1.17 | 1.17[.-]* | 1.18 | 1.18[.-]* | 1.19 | 1.19[.-]* | 1.20 | 1.20-* | 1.20.[0-4] | 1.20.[0-4][.-]*) java=17 ;;
        1.20.[5-9] | 1.20.[5-9][.-]* | 1.21 | 1.21[.-]*) java=21 ;;
      esac
      case "$version" in
        '')
          case "$TYPE" in
            AUTO_CURSEFORGE | MODRINTH | FTBA | CUSTOM) reason="a server whose Minecraft version is unknown" ;;
          esac
          ;;
        [Ll][Aa][Tt][Ee][Ss][Tt] | [Ss][Nn][Aa][Pp][Ss][Hh][Oo][Tt]) ;;
        1.* | [1-9][0-9] | [1-9][0-9].*) reason="Minecraft $version" ;;
        *) reason="Minecraft $version (no release number, so the newest Java)" ;;
      esac
      ;;
  esac
  if [ -x "/opt/java/$java/bin/java" ]; then
    export JAVA_HOME="/opt/java/$java" PATH="/opt/java/$java/bin:$PATH"
    echo "[java] Java $java chosen automatically for $reason. Choose a Java version in the settings to override it."
  else
    # The image of the variant AUTO is not pinned yet: the server keeps the Java 25 of the image.
    echo "[java] Java $java would fit $reason, but this image only has Java 25: the server runs on Java 25. Choose a Java version in the settings if it does not start."
    java=25
  fi
  # The Vector API (SIMD flags) exists from Java 16 on; with an older Java the JVM would not start.
  if [ "$java" -lt 16 ] && [ "${USE_SIMD_FLAGS:-}" = true ]; then
    unset USE_SIMD_FLAGS
    echo "[java] SIMD flags are ignored: they need Java 16 or newer."
  fi
  unset version java reason
fi
unset MC_JAVA MC_JAVA_FOR_VERSION
exec /image/scripts/start
