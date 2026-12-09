# shellcheck shell=bash
# shellcheck source-path=SCRIPTDIR

# Initialize Homebrew once in login shells so child shells inherit it without repeated work.
if [[ -x /opt/homebrew/bin/brew ]]; then
  eval "$(/opt/homebrew/bin/brew shellenv bash)"
fi

. "$HOME/.bashrc"
