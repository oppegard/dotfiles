# Repository Instructions

Run `mise run lint` and `mise run test:integration` to verify changes. The ordinary suite skips bootstrap. Never set `DOTFILES_INTEGRATION_DISPOSABLE` by hand.

On an Apple silicon Mac, use `./bin/test-integration-vm` for the full suite. It requires Tart 2.43.0 already installed under `~/.local/share/mise/installs/tart/2.43.0`. The launcher copies tracked and non-ignored untracked files into a disposable guest. Keep secrets out of that input. Run `test/integration/run-disposable` only inside a VM you intend to discard.

See the [README](README.md) for repository-specific workflows.
