#!/bin/sh
# Contract of ipshosting/steam, run by the bases workflow inside the built image (read-only root, arbitrary user).
set -eu
for tool in curl jq unzip tar xz bzip2; do command -v "$tool" >/dev/null; done
test -e /usr/lib32/libstdc++.so.6
dpkg --print-foreign-architectures | grep -qx i386
locale -a | grep -qix en_US.utf8
test "$LANG" = en_US.UTF-8
