# shellcheck shell=bash
# shellcheck source-path=SCRIPTDIR/../..

# If not running interactively, don't do anything
[[ $- != *i* ]] && return

# Detect the OS once so every sourced shell fragment shares one portable lookup.
__os="$(uname -s)"

# shellcheck source=/dev/null
[[ -r "$HOME/.config/shell/local" ]] && source "$HOME/.config/shell/local"

source "$HOME/.config/shell/envs.sh"
source "$HOME/.config/shell/aliases.sh"
source "$HOME/.config/shell/functions.sh"
source "$HOME/.config/shell/inits.sh"

if [ -n "${REX_BIN_DIR:-}" ]; then
  export PATH="$REX_BIN_DIR:$PATH"
fi

unset __os
