# shellcheck shell=sh
# /etc/profile.d/ips-workspace.sh of ipshosting/workspace, read by login shells (ipsd runs bash -l and bash -lc). The
# root filesystem is read-only: npm installs global packages under HOME, and their executables are on the PATH.
if [ -n "${HOME:-}" ] && [ "$HOME" != / ]; then
	NPM_CONFIG_PREFIX="$HOME/.local"
	export NPM_CONFIG_PREFIX
	case ":$PATH:" in
	*":$HOME/.local/bin:"*) ;;
	*) PATH="$HOME/.local/bin:$PATH" ;;
	esac
	export PATH
fi
