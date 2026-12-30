#!/usr/bin/env bash

set -euo pipefail

repository_directory="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
checker="$repository_directory/bin/check-gh-credential-helper"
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

stub_directory="$temporary_directory/bin"
# Git looks for git-credential-osxkeychain here, so tests never open Keychain.
git_exec_directory="$temporary_directory/git-exec"
system_gitconfig="$temporary_directory/system-gitconfig"

write_stub "$stub_directory/uname" <<'STUB'
#!/bin/sh
printf '%s\n' "$TEST_OS"
STUB

write_stub "$stub_directory/gh" <<'STUB'
#!/bin/sh
[ "$*" = "--version" ] || exit 64
printf '%s\n' 'gh version 2.101.0 (test)'
STUB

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
case "$*" in
  "exec --quiet gh -- gh --version")
    printf 'gh version %s (test)\n' "${TEST_RESOLVED_VERSION:-2.101.0}"
    ;;
  "exec --quiet gh -- gh auth git-credential get")
    printf '%s\n' 'username=gh' 'password=fake'
    ;;
  *) exit 64 ;;
esac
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
      PATH="$stub_directory:$PATH" \
      GIT_CEILING_DIRECTORIES="$temporary_directory" \
      GIT_CONFIG_SYSTEM="$system_gitconfig" \
      GIT_TERMINAL_PROMPT=0 \
      HK=0 \
      TEST_OS="$os" \
      TEST_RESOLVED_VERSION="${TEST_RESOLVED_VERSION:-}" \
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

for os in Darwin Linux; do
  isolated "$os" "$checker" || fail "expected the managed $os config to pass"
  if TEST_RESOLVED_VERSION=2.102.0 isolated "$os" "$checker" 2>/dev/null; then
    fail "expected a resolver-version mismatch to be rejected on $os"
  fi
done

for os in Darwin Linux; do
  isolated "$os" git config --global --unset-all \
    credential.https://github.com.helper
done
isolated Darwin "$checker" ||
  fail "expected macOS to install gh without a gh credential helper"

if missing_helper_output="$(isolated Linux "$checker" 2>&1)" ||
  [[ "$missing_helper_output" != *"ERROR: Git credential helper for github.com"* ]]; then
  fail "expected a missing helper to produce a controlled rejection"
fi

isolated Linux git config --global credential.https://github.com.helper \
  '!/Users/test/.local/share/mise/installs/gh/2/gh_2.102.0_macOS_arm64/bin/gh auth git-credential'
if isolated Linux "$checker" 2>/dev/null; then
  fail "expected a version-pinned GitHub helper to be rejected"
fi
