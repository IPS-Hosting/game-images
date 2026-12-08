# Base of the variant AUTO of ipshosting/minecraft (javaVersion AUTO): the itzg image with Java 25 plus the Temurin
# runtimes of the older Java versions in /opt/java/<major>. The start shell of games/minecraft/game.yaml chooses one of
# them for the Minecraft version of the server and sets JAVA_HOME and PATH. /usr/local/bin/mc-image-helper keeps the
# helper of the image on Java 25 (it needs Java 17 or newer) and reports the chosen Java to the start scripts.
FROM docker.io/itzg/minecraft-server:java25@sha256:f4375fbbc3e5f797c394856739ea664442d2b5c647470d2c9c7735a96406f8d3
COPY --from=docker.io/library/eclipse-temurin:8-jre-noble@sha256:9fc0cef2c1bdd270a38acac353352829e908c4b23d6296da9989b07235646dd4 /opt/java/openjdk /opt/java/8
COPY --from=docker.io/library/eclipse-temurin:11-jre-noble@sha256:da2beedfcb6fddc2bddb6b34acdcda398ecd462171a7129e39dd6377a6668c61 /opt/java/openjdk /opt/java/11
COPY --from=docker.io/library/eclipse-temurin:17-jre-noble@sha256:115348f555cbf3025f5e4815e942538d642038a74976b6236cd6130f3b039004 /opt/java/openjdk /opt/java/17
COPY --from=docker.io/library/eclipse-temurin:21-jre-noble@sha256:d8c4be3c3bfbb003cf84ce7ad32dd73533cee8f21bd8a0a1f9a38eaddcdfd443 /opt/java/openjdk /opt/java/21
COPY mc-image-helper /usr/local/bin/mc-image-helper
RUN test -x /usr/bin/mc-image-helper \
	&& ln -s /opt/java/openjdk /opt/java/25 \
	&& for major in 8 11 17 21 25; do "/opt/java/$major/bin/java" -version 2>/dev/null || exit 1; done
