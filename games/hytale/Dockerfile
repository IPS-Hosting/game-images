# Base of ipshosting/hytale (cartridge SPEC §16): ipshosting/steam plus a Java 25 runtime made with jlink. The image
# also runs the install script stage (Hytale downloader).
FROM docker.io/library/eclipse-temurin:25@sha256:ce2ef9d2d67a68de5e196d4de9d743327c44a10b57fe02ec39f572c652cacfd3 AS jre-build
RUN $JAVA_HOME/bin/jlink \
	--module-path $JAVA_HOME/jmods \
	--add-modules java.se,jdk.management,jdk.net,jdk.crypto.ec,jdk.unsupported,jdk.zipfs,jdk.localedata,jdk.charsets,jdk.security.auth,jdk.naming.dns,jdk.naming.rmi \
	--strip-debug \
	--no-man-pages \
	--no-header-files \
	--compress=zip-6 \
	--output /javaruntime

FROM docker.io/ipshosting/steam:2026.12.01@sha256:49a61f46ab59ced32f977b0ba59b14c66b649348352fd80cf8ed5b506eea5ec4
ENV JAVA_HOME=/opt/java/openjdk
ENV PATH="${JAVA_HOME}/bin:${PATH}"
COPY --from=jre-build /javaruntime $JAVA_HOME
