# shellcheck shell=bash

export PATH="$PATH:$HOME/.local/bin"
export DO_NOT_TRACK=1 # https://donottrack.sh/
export EDITOR="nvim"

export HISTSIZE=10000
export HISTFILESIZE=20000
# Omit secret-prefixed and consecutive duplicate commands from history.
export HISTCONTROL="ignoreboth:ignoredups"
# Append history at session exit instead of overwriting history from other shells.
shopt -s histappend

export HOMEBREW_NO_ENV_HINTS=1
export HOMEBREW_AUTO_UPDATE_QUIET=1
export RIPGREP_CONFIG_PATH="$HOME/.config/ripgreprc"
export BAT_STYLE="-numbers"

if [ "$__os" = "Darwin" ]; then
  export PATH="$PATH:/Applications/Visual Studio Code.app/Contents/Resources/app/bin"
fi
