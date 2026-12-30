# Bootstrap a new Mac

Use this checklist on a fresh Apple Silicon Mac. Use a native Terminal session. Keep the same window open until step 12. If you reopen Terminal during setup, repeat [step 3](#3-choose-a-profile) and return to the directory for your current step.

If this Mac already uses these dotfiles, skip to [Switch an existing Mac to Keychain](#switch-an-existing-mac-to-keychain).

## Before you start

- [ ] Back up any files you need to keep. Bootstrap changes the login shell, macOS defaults and system files, including `/etc/pam.d/sudo_local`. It also installs a background service that can publish changes to tracked files.
- [ ] Confirm that you can push to both GitHub repositories. `oppegard/dotfiles` contains the setup scripts and shared configuration. `oppegard/setup` contains the history of tracked files in plain text. **Keep the setup repository private.**

### 1. Prepare macOS and your accounts

- [ ] Install macOS updates and restart if prompted. Use an administrator account with access to `sudo`.
- [ ] Sign in to the App Store with the Apple Account that owns [the apps mise installs](files/home/.config/mise/config.macos.toml), including Clocker.
- [ ] If another SSH host uses the 1Password SSH agent, install the desktop app and enable the agent. If you need the separate work key, restore it securely to `~/.ssh/memex_id_ed25519` with mode `600`. GitHub uses HTTPS.

### 2. Install Apple's Command Line Tools

```sh
xcode-select --install
```

- [ ] Wait for the installer to finish. Confirm that the first command prints a developer directory and the second prints a Git version.

```sh
xcode-select -p
git --version
```

### 3. Choose a profile

- [ ] Run one of these commands. The first bootstrap uses the profile to choose which files to track.

| Mac | Command |
| --- | --- |
| Personal | `export MISE_ENV=home` |
| Work | `export MISE_ENV=work` |

- [ ] Enable the macOS configuration for this session. Check that the output shows your profile and `true`.

```sh
export MISE_AUTO_ENV=true
printf 'MISE_ENV=%s MISE_AUTO_ENV=%s\n' "$MISE_ENV" "$MISE_AUTO_ENV"
```

### 4. Save a GitHub token in macOS Keychain

Git shares one Keychain entry across repositories on `github.com`. A classic personal access token (PAT) with the `repo` scope grants broad access to your personal repositories and those you can access in organizations that allow it. Leave `credential.useHttpPath` unset so Git reuses the token across repositories.

- [ ] Check each work organization's [token policy](https://docs.github.com/en/organizations/managing-programmatic-access-to-your-organization/setting-a-personal-access-token-policy-for-your-organization). If an organization blocks classic PATs, [configure separate credentials](https://docs.github.com/en/account-and-profile/how-tos/account-management/managing-multiple-accounts) for that organization.
- [ ] [Create a classic PAT](https://github.com/settings/tokens/new) as `oppegard`. Name it for this Mac. Choose an expiration date within each organization's lifetime limit. Select only the [scopes](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps) you need.

| Scope | When to select it |
| --- | --- |
| `repo` | Required to clone and push private repositories, including `oppegard/setup`. |
| `workflow` | You push changes to GitHub Actions workflows. |
| `read:packages` | You also use this token to download private GitHub Packages. |
| `gist` | You create or update Gists. |

*NOTE:* Additional scopes aren't appropriate for this PAT because it's intended strictly for `git` cli usage.

- [ ] Select **Generate token** and copy the token. Keep it out of shell commands and files.
- [ ] If a work organization uses SSO, open [Tokens (classic)](https://github.com/settings/tokens). Next to the token, select **Configure SSO**, then **Authorize** for each organization. If the option is missing, [sign in through the organization's identity provider](https://docs.github.com/en/authentication/authenticating-with-single-sign-on/authorizing-a-personal-access-token-for-use-with-single-sign-on) first.
- [ ] Run the command below. Enter `oppegard` as the username. Paste the PAT at the password prompt. If Git uses an old token without prompting, [update the Keychain entry](#git-cannot-read-the-private-repository).

```sh
git -c credential.helper= -c credential.helper=osxkeychain \
  ls-remote https://github.com/oppegard/setup.git HEAD
```

Git uses only Keychain for this command. It saves the token after GitHub accepts it.

- [ ] Repeat the request with prompts disabled. Both calls must print a commit ID and `HEAD`. A public clone can succeed without credentials.

```sh
GIT_TERMINAL_PROMPT=0 git -c credential.helper= -c credential.helper=osxkeychain \
  ls-remote https://github.com/oppegard/setup.git HEAD
```

## Install the dotfiles

### 5. Clone the repository

- [ ] Clone into `~/src/dotfiles`. Confirm that both URLs use `https://github.com/oppegard/dotfiles.git`.

```sh
mkdir -p "$HOME/src"
git clone https://github.com/oppegard/dotfiles.git "$HOME/src/dotfiles"
cd "$HOME/src/dotfiles"
git remote -v
```

### 6. Run the first bootstrap

- [ ] Run [dotf](bin/dotf) from the checkout. Review installation and administrator prompts as they appear.

```sh
./bin/dotf run
```

[The bootstrap script](bin/bootstrap) links `~/.dotfiles` to the checkout and installs Homebrew and mise if needed. It runs mise bootstrap, applies dotfiles, installs locked tools and syncs skills. Wait for `Tool prerequisites installed`. Follow steps 7 through 10 before you run `setup.sh`.

### 7. Verify the active profile and Git helper

- [ ] Load Homebrew and mise in the current shell. Switch to your home directory so the project configuration does not override the global settings.

```sh
eval "$(/opt/homebrew/bin/brew shellenv bash)"
export PATH="$HOME/.local/bin:$PATH"
cd "$HOME"
readlink "$HOME/.dotfiles"
cat "$HOME/.config/mise/miserc.toml"
mise config ls
```

The link should point to `~/src/dotfiles`. Look for `env = ["home"]` or `env = ["work"]` and `auto_env = true` in the rendered file. Confirm that mise lists `config.macos.toml`. If the profile is wrong, [repair the profile](#mise-cannot-find-the-profile-or-macos-tasks) before you restore files.

- [ ] [Verify GitHub access](#verify-github-access). Stop if Git cannot read the private repository without a prompt.

### 8. Restore private history

- [ ] Review the files mise proposes to restore. A checkpoint can include AWS, Claude and Codex settings. Check paths and status without printing file contents.

```sh
mise bootstrap --adopt https://github.com/oppegard/setup.git --only dotfiles
```

The first bootstrap can create files before you restore their saved versions. If mise reports a conflict, [compare the files](#history-adoption-stops-at-a-conflict) before you continue. Do not use `--replace-history` to bypass a conflict. It discards the Mac's local history.

- [ ] Confirm that the origin is `https://github.com/oppegard/setup.git`. Check the tracked paths against your profile and resolve any missing files or conflicts.

```sh
mise dotfiles origin
mise dotfiles paths
mise dotfiles status
```

| Profile | Files to check |
| --- | --- |
| Both | `~/.codex/config.toml` and `~/.codex/rules/default.rules`. [The home rules file may need a separate restore](#the-home-codex-rules-file-is-missing). |
| Work | Also check `~/.aws/config`, `~/.claude/settings.json` and any saved project settings such as `~/src/drafthouse/mise.toml`. |

### 9. Set the Git identity for this Mac

- [ ] Create `~/.config/git/local` as a regular file outside the repository.

```sh
mkdir -p "$HOME/.config/git"
"${EDITOR:-vi}" "$HOME/.config/git/local"
```

Use this entry on a personal Mac. On a work Mac, replace the email address with `glenn.oppegard@focused.io`. For both identities on one Mac, see [the local Git example](files/home/.config/git/local.example).

```gitconfig
[user]
    email = oppegard@gmail.com
```

- [ ] Confirm that Git reports your name and the email address you chose.

```sh
git config --global --includes --get user.name
git config --global --includes --get user.email
```

### 10. Import the BetterDisplay profile

Setup exports live preferences before it opens BetterDisplay. On a new Mac, import the saved profile first so setup has preferences to export.

- [ ] Install BetterDisplay and confirm the import. The task prints the backup path, imports the managed settings and opens the app.

```sh
brew install --cask betterdisplay
mise -C "$HOME/src/dotfiles" run betterdisplay:import
mise -C "$HOME/src/dotfiles" run betterdisplay:check
```

Continue when the check reports that the profile matches. If the preference domain is missing, [initialize BetterDisplay](#betterdisplay-cannot-import-or-export-preferences).

## Finish setup

### 11. Run the setup script

[The setup script](bin/setup.sh) pushes local commits before it pulls updates. It applies system settings, upgrades packages, prunes unused tools and runs `brew cleanup`. It also exports the BetterDisplay profile to the checkout.

- [ ] Check the profile and review any local changes or commits before you run setup.

```sh
cd "$HOME/src/dotfiles"
printf 'Using mise profile: %s\n' "$MISE_ENV"
git status --short --branch
```

- [ ] Run setup. The script opens BetterDisplay and Clocker at the end. If it stops with an error, fix the cause before you retry.

```sh
./bin/setup.sh
```

### 12. Start a new login shell

- [ ] Quit Terminal and reopen it. If the new login shell has not taken effect, sign out of macOS and sign back in.

```sh
cd "$HOME"
printf '%s\n' "$SHELL"
command -v bash
command -v mise
mise --version
mise config ls
```

Both shell paths should be `/opt/homebrew/bin/bash`. Confirm that mise reports a version and loads `config.macos.toml` without the temporary exports from step 3.

### 13. Check automatic history sync

- [ ] [Verify GitHub access](#verify-github-access) in the new shell. Inspect the origin and pending changes.

```sh
mise dotfiles origin
mise dotfiles status
```

- [ ] If the origin, branch or mode differs from the values below, review the pending checkpoints before you reconnect. **Connecting can publish saved files.** Confirm the proposed settings only if you intend to share those checkpoints.

```sh
mise dotfiles origin set https://github.com/oppegard/setup.git --branch main --sync sync
```

- [ ] If you changed the origin or the watcher is stopped, apply the service and restart it.

```sh
mise bootstrap services apply
launchctl kickstart -k "gui/$(id -u)/dev.mise.mise-history"
```

- [ ] Confirm that the watcher runs and captures changes to this store. Check for sync errors. Use status for this check. `mise dot sync` can publish local changes.

```sh
mise bootstrap services status
mise dotfiles status
launchctl print "gui/$(id -u)/dev.mise.mise-history"
```

### 14. Check the installation

```sh
mise doctor
mise bootstrap status --missing
mise -C "$HOME/src/dotfiles" run betterdisplay:check
brew bundle check --file="$HOME/src/dotfiles/Brewfile"
git -C "$HOME/src/dotfiles" status --short
```

- [ ] Resolve missing packages and settings. Check that BetterDisplay matches the saved profile. Review any changes to the checkout, especially `files/macos/BetterDisplay.plist`.

### 15. Finish app setup

- [ ] Open the apps you use. Check licenses, login items and macOS permissions. Verify BetterDisplay sync, Clocker calendars and the SoundSource audio component. Check shortcuts and input permissions for Rectangle Pro, LinearMouse and Ghostty.

### 16. Sign in to optional services

- [ ] For GitHub CLI, run `gh auth status`. If needed, run `gh auth login --hostname github.com --git-protocol https --web`. Decline the prompt to authenticate Git. Avoid `gh auth setup-git` because it replaces the Keychain helper.
- [ ] On a work Mac, sign in to AWS, Drafthouse, Claude and Codex as needed. Restoring configuration files leaves login sessions and Keychain entries on the original Mac.

## GitHub access

### Switch an existing Mac to Keychain

If you already use a classic PAT for GitHub in Keychain, keep it. Otherwise, [save the token](#4-save-a-github-token-in-macos-keychain). Once your linked checkout includes [the Keychain settings](files/home/.config/gitconfig.macos), apply the macOS link and run the checks below. Git rewrites GitHub and Gist SSH URLs to HTTPS without changing stored remotes.

```sh
mise dotfiles apply '~/.config/gitconfig.macos'
```

Leave the 1Password SSH agent enabled if you use it for other hosts. [The SSH configuration](files/home/.ssh/config) still points to that agent. GitHub HTTPS transfers bypass SSH. Git leaves commits unsigned by default.

### Verify GitHub access

```sh
git config --get-urlmatch credential.helper https://github.com/oppegard/setup.git
GIT_TERMINAL_PROMPT=0 git ls-remote https://github.com/oppegard/setup.git HEAD
```

Expect `osxkeychain`, then a commit ID and `HEAD`. If either check fails, [inspect the helper and token](#git-cannot-read-the-private-repository). A successful `gh auth status` verifies only the CLI login.

For each work organization, replace `ORG/PRIVATE_REPO` with a private repository you can read. Run the check without prompts.

```sh
GIT_TERMINAL_PROMPT=0 git ls-remote --exit-code https://github.com/ORG/PRIVATE_REPO.git HEAD
```

A commit ID and `HEAD` confirm read access. If only one organization fails, check its SSO authorization and classic PAT policy before replacing the token.

## Troubleshooting

### Git cannot read the private repository

```sh
git -C "$HOME/src/dotfiles" remote get-url origin
git config --show-origin --get-all credential.https://github.com.helper
```

- If the dotfiles URL still uses SSH, check that `~/.gitconfig` points to the [managed Git config](files/home/.gitconfig).
- If the helper list ends with `gh`, [apply the macOS link](#switch-an-existing-mac-to-keychain). An empty entry followed by `osxkeychain` clears earlier helpers and selects Keychain.
- If Git uses Keychain, check the token's expiration and `repo` scope. To replace a stale token, open Keychain Access and find the `github.com` internet password for `oppegard`. [Update the entry](https://docs.github.com/en/get-started/git-basics/updating-credentials-from-the-macos-keychain) and [verify access](#verify-github-access) again.

### Mise cannot find the profile or macOS tasks

If the shell cannot find mise, run `export PATH="$HOME/.local/bin:$PATH"` and check `mise --version`. Repeat [step 3](#3-choose-a-profile). Check that mise loads the macOS configuration and lists the expected tasks.

```sh
mise -C "$HOME/src/dotfiles/files/home/.config/mise" config ls
mise -C "$HOME/src/dotfiles" tasks ls
```

If the saved profile is missing or wrong, preview the template change. Apply it only if the preview shows the intended profile. Repeat [step 7](#7-verify-the-active-profile-and-git-helper).

```sh
mise -C "$HOME/src/dotfiles/files/home/.config/mise" dotfiles diff "$HOME/.config/mise/miserc.toml"
mise -C "$HOME/src/dotfiles/files/home/.config/mise" dotfiles apply "$HOME/.config/mise/miserc.toml"
```

### History adoption stops at a conflict

Replace `PATH` with the file reported by mise. Inspect the diff privately because it can contain credentials.

```sh
mise dotfiles status
mise dotfiles conflicts PATH
```

Choose one version for each conflict. When you resolve the last one, mise can apply all incoming changes.

- To take the saved version, run `mise dotfiles pull --take-remote PATH`.
- To keep the local file, save it with `mise dotfiles save PATH`, then run `mise dotfiles pull --keep-local PATH`. The next sync can publish that version.

Check `mise dotfiles status` before you return to [step 8](#8-restore-private-history). If mise reports unrelated histories, [review the recovery options](https://mise.jdx.dev/bootstrap/setup.html#when-the-machine-already-has-these-files) before you replace either history.

### The home Codex rules file is missing

The home profile declares `~/.codex/rules/default.rules`, but a saved copy may be missing. Restore it from an existing home Mac or let Codex create it. Review the rules before saving them. The watcher can publish the checkpoint.

```sh
mise dotfiles save "$HOME/.codex/rules/default.rules" --description "save home Codex rules"
```

### BetterDisplay cannot import or export preferences

Open BetterDisplay once, finish its first-run setup and quit it. Repeat [the import and check](#10-import-the-betterdisplay-profile). If `setup.sh` stopped during export, rerun it after the check passes.

### The App Store cannot install Clocker

Sign in with the Apple Account that owns Clocker. If needed, get Clocker from the App Store manually. Retry the bootstrap or setup command that stopped.
