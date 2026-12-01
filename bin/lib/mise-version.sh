#!/bin/bash

read_mise_version() {
  local version extra
  if ! {
    IFS= read -r version && ! { IFS= read -r extra || [ -n "$extra" ]; }
  } <"$1" || [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    printf 'Error: %s must contain one exact mise version (X.Y.Z).\n' "$1" >&2
    return 1
  fi
  printf '%s\n' "$version"
}

verify_mise_version() {
  local expected="$1" actual
  if ! actual=$(mise --version); then
    printf 'Error: expected mise %s; selected mise is missing or failed.\n' "$expected" >&2
    return 1
  fi
  actual="${actual%% *}"
  if [ "$actual" != "$expected" ]; then
    printf 'Error: expected mise %s; actual %s (%s).\n' "$expected" "$actual" "$(command -v mise)" >&2
    return 1
  fi
}
