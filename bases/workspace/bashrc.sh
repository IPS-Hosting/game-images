# shellcheck shell=bash
# /etc/ips-workspace/bashrc.sh of ipshosting/workspace: colours for every interactive bash. The end of /etc/bash.bashrc
# sources it, so it runs in interactive non-login shells (VS Code terminal: bash) and, through /etc/profile, in
# interactive login shells (web terminal and SSH of ipsd: bash -l). It runs before the files of the user in HOME
# (~/.bashrc, ~/.bash_profile, ~/.profile), so their aliases and PS1 win; the image never creates those files.
# Non-interactive shells (bash -lc, bash -c of the VS Code server) do not read it: no aliases, no output.

case $- in
*i*) ;;
*) return 0 ;;
esac
# Once per shell (not exported: a nested interactive bash needs the aliases again).
[ -n "${__ips_workspace_bashrc-}" ] && return 0
__ips_workspace_bashrc=1

# LS_COLORS for ls and tree, from ~/.dircolors when the user has one.
if command -v dircolors >/dev/null 2>&1; then
	if [ -r "$HOME/.dircolors" ]; then
		eval "$(dircolors -b "$HOME/.dircolors")"
	else
		eval "$(dircolors -b)"
	fi
fi

# --color=auto colours a terminal only, never a pipe or a file.
alias ls='ls --color=auto'
alias grep='grep --color=auto'
alias egrep='egrep --color=auto'
alias fgrep='fgrep --color=auto'
alias diff='diff --color=auto'
alias ip='ip --color=auto'

# less shows colours (ANSI sequences) instead of escaped codes, e.g. of ls | less, git and the logs in
# ~/.ips-hosting/logs. A LESS of the user (environment or ~/.bashrc) wins.
export LESS="${LESS--R}"

# user@host:cwd$ in colour (green user@host, blue cwd), like the colour prompt of Debian; plain on a dumb terminal.
case "${TERM:-dumb}" in
dumb | unknown) PS1='\u@\h:\w\$ ' ;;
*) PS1='\[\e[1;32m\]\u@\h\[\e[0m\]:\[\e[1;34m\]\w\[\e[0m\]\$ ' ;;
esac
