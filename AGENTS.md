# Repository Instructions

Run `mise run lint` and `mise run test:integration` to verify changes. Enable the bootstrap test with `DOTFILES_INTEGRATION_DISPOSABLE=1` only on a disposable machine. On an Apple silicon Mac, run `mise run test:integration:vm` to run the full suite, bootstrap included, in a disposable macOS VM.

See the [README](README.md) for repository-specific workflows.
