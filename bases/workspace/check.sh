#!/bin/sh
# Contract of ipshosting/workspace, run by the bases workflow inside the built image (read-only root, arbitrary user).
# It needs a writable /tmp, as ipsd mounts one: podman --read-only mounts a tmpfs there, docker needs --tmpfs /tmp.
set -eu

for tool in bash git curl ssh node npm python3 rg jq less nano vi ps htop tmux zip unzip xz tar rsync ip locale; do
	command -v "$tool" >/dev/null || {
		echo "missing: $tool" >&2
		exit 1
	}
done
test -x /usr/local/bin/ips-workspace
test -x /usr/local/bin/ips-forward
locale -a | grep -qix en_US.utf8
test "$LANG" = en_US.UTF-8
git --version
echo "node $(node --version), $(python3 --version)"

# HOME in a writable directory, as ipsd points it into the data directory.
HOME=$(mktemp -d)/home
export HOME
mkdir "$HOME"
bash -lc true
test "$(bash -lc 'npm config get prefix')" = "$HOME/.local"
bash -lc 'case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) exit 1 ;; esac'
git config --global user.name workspace-check
test -f "$HOME/.gitconfig"
python3 -m venv "$HOME/venv"
"$HOME/venv/bin/python" -m pip --version >/dev/null

# ips-forward relays to the loopback address and refuses other hosts (exit code 2).
code=0
ips-forward tcp 10.0.0.1 22 </dev/null 2>/dev/null || code=$?
test "$code" = 2
python3 - "$HOME/port" <<'EOF' &
import os, socket, sys
server = socket.socket()
server.bind(("127.0.0.1", 0))
server.listen(1)
with open(sys.argv[1] + ".tmp", "w") as f:
    f.write(str(server.getsockname()[1]))
os.rename(sys.argv[1] + ".tmp", sys.argv[1])
conn, _ = server.accept()
data = b""
while chunk := conn.recv(4096):
    data += chunk
conn.sendall(data.upper())
conn.close()
EOF
server=$!
i=0
while [ ! -f "$HOME/port" ] && [ "$i" -lt 50 ]; do
	sleep 0.1
	i=$((i + 1))
done
test "$(printf ping | ips-forward tcp 127.0.0.1 "$(cat "$HOME/port")")" = PING
wait "$server"

# ips-workspace hold creates HOME and exits with 0 on SIGTERM.
HOME="$HOME/hold" ips-workspace hold &
hold=$!
sleep 1
test -d "$HOME/hold"
kill -TERM "$hold"
wait "$hold"
echo "ipshosting/workspace: contract ok"
