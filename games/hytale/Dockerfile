# Base of ipshosting/hytale (cartridge SPEC §16): ipshosting/steam plus a Java 25 runtime made with jlink. The image
# also runs the install script stage (Hytale downloader).
FROM docker.io/library/eclipse-temurin:25@sha256:a3004be8af9de358fb952d3535a3c3475d16d32430b9dff29f91a6fb8f9c8677 AS jre-build
RUN $JAVA_HOME/bin/jlink \
	--module-path $JAVA_HOME/jmods \
	--add-modules java.se,jdk.management,jdk.net,jdk.crypto.ec,jdk.unsupported,jdk.zipfs,jdk.localedata,jdk.charsets,jdk.security.auth,jdk.naming.dns,jdk.naming.rmi \
	--strip-debug \
	--no-man-pages \
	--no-header-files \
	--compress=zip-6 \
	--output /javaruntime

FROM docker.io/ipshosting/steam:2026.12.08@sha256:4277877e60018ddbe3bb11b810a3bcf5b7807b7c0f2ad3c87e4feccc0a3b9841
ENV JAVA_HOME=/opt/java/openjdk
ENV PATH="${JAVA_HOME}/bin:${PATH}"
COPY --from=jre-build /javaruntime $JAVA_HOME
