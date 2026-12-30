#!/usr/bin/env bash

set -euo pipefail

repository_directory="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
managed_home="$repository_directory/files/home"
temporary_directory="$(mktemp -d "${TMPDIR:-/tmp}/gh-credential-helper-test.XXXXXX")"

cleanup() {
  rm -rf "$temporary_directory"
}
trap cleanup EXIT

fail() {
  echo "$*" >&2
  exit 1
}

expect_equal() {
  [ "$2" = "$3" ] || fail "$1: expected '$2', got '$3'"
}

write_stub() {
  mkdir -p "$(dirname "$1")"
  cat >"$1"
  chmod +x "$1"
}

# Git looks for git-credential-osxkeychain here, so tests never open Keychain.
git_exec_directory="$temporary_directory/git-exec"
system_gitconfig="$temporary_directory/system-gitconfig"

write_stub "$git_exec_directory/git-credential-osxkeychain" <<'STUB'
#!/bin/sh
[ "$*" = "get" ] || exit 64
printf '%s\n' 'username=keychain' 'password=fake'
STUB

git config --file "$system_gitconfig" credential.helper \
  '!printf "username=system\npassword=fake\n"; :'

for os in Darwin Linux; do
  home="$temporary_directory/$os"
  mkdir -p "$home/.config"
  cp "$managed_home/.gitconfig" "$home/.gitconfig"
  write_stub "$home/.local/bin/mise" <<'STUB'
#!/bin/sh
[ "$MISE_EXEC_AUTO_INSTALL" = 0 ] || exit 64
[ "$*" = "exec --quiet gh -- gh auth git-credential get" ] || exit 64
printf '%s\n' 'username=gh' 'password=fake'
STUB
done
cp "$managed_home/.config/gitconfig.macos" "$temporary_directory/Darwin/.config/"

isolated() {
  local os="$1"
  shift
  (
    cd "$temporary_directory/$os"
    env -i \
      HOME="$temporary_directory/$os" \
      PATH="$PATH" \
      GIT_CEILING_DIRECTORIES="$temporary_directory" \
      GIT_CONFIG_SYSTEM="$system_gitconfig" \
      GIT_TERMINAL_PROMPT=0 \
      HK=0 \
      "$@"
  )
}

credential_username() {
  printf 'url=%s\n\n' "$2" |
    isolated "$1" env GIT_EXEC_PATH="$git_exec_directory" git credential fill |
    sed -n 's/^username=//p'
}

for host in github.com gist.github.com; do
  expect_equal "macOS helper for $host" keychain \
    "$(credential_username Darwin "https://$host/owner/repo.git")"
  expect_equal "Linux helper for $host" gh \
    "$(credential_username Linux "https://$host/owner/repo.git")"
done

expect_remote_url() {
  isolated Darwin git -C repo remote set-url origin "$1"
  expect_equal "fetch URL for $1" "$2" \
    "$(isolated Darwin git -C repo remote get-url origin)"
  expect_equal "push URL for $1" "$2" \
    "$(isolated Darwin git -C repo remote get-url --push origin)"
  expect_equal "stored URL for $1" "$1" \
    "$(isolated Darwin git -C repo config remote.origin.url)"
}

isolated Darwin git init --quiet repo
isolated Darwin git -C repo remote add origin placeholder
for host in github.com gist.github.com; do
  https_url="https://$host/owner/repo.git"
  expect_remote_url "git@$host:owner/repo.git" "$https_url"
  expect_remote_url "ssh://git@$host/owner/repo.git" "$https_url"
  expect_remote_url "$https_url" "$https_url"
done
expect_remote_url git@gitlab.com:owner/repo.git git@gitlab.com:owner/repo.git

isolated Darwin git -C repo config user.email test@example.com
isolated Darwin git -C repo commit --quiet --allow-empty -m test
commit="$(isolated Darwin git -C repo cat-file commit HEAD)"
if [[ "$commit" == *gpgsig* ]]; then
  fail "expected commits to be unsigned by default"
fi
