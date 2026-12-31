# Base of the variant AUTO of ipshosting/minecraft (javaVersion AUTO): the itzg image with Java 25 plus the Temurin
# runtimes of the older Java versions in /opt/java/<major>. The start shell of games/minecraft/game.yaml chooses one of
# them for the Minecraft version of the server and sets JAVA_HOME and PATH. /usr/local/bin/mc-image-helper keeps the
# helper of the image on Java 25 (it needs Java 17 or newer) and reports the chosen Java to the start scripts.
FROM docker.io/itzg/minecraft-server:java25@sha256:f4375fbbc3e5f797c394856739ea664442d2b5c647470d2c9c7735a96406f8d3
COPY --from=docker.io/library/eclipse-temurin:8-jre-noble@sha256:38b3e9d4502b41b7121d487d21d9ecaec97a785f3db956d5016234f621e9b72a /opt/java/openjdk /opt/java/8
COPY --from=docker.io/library/eclipse-temurin:11-jre-noble@sha256:f2b938d7433b93447f3382ab3b8944dead84eac8f007ac169d91a086ae7b5be4 /opt/java/openjdk /opt/java/11
COPY --from=docker.io/library/eclipse-temurin:17-jre-noble@sha256:f6a19c1962bad247c71c7a265ea3bd4798a09791fd09b5b43ef91cca6c70902e /opt/java/openjdk /opt/java/17
COPY --from=docker.io/library/eclipse-temurin:21-jre-noble@sha256:24993b031606539deb2743c4623a63285995177fcabbf8f99378a241dddab5f7 /opt/java/openjdk /opt/java/21
COPY mc-image-helper /usr/local/bin/mc-image-helper
RUN test -x /usr/bin/mc-image-helper \
	&& ln -s /opt/java/openjdk /opt/java/25 \
	&& for major in 8 11 17 21 25; do "/opt/java/$major/bin/java" -version 2>/dev/null || exit 1; done
