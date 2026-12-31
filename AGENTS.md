# Repository Instructions

Run `mise run lint` and `mise run test:integration` to verify changes. The ordinary suite uses real tools and temporary repositories. It excludes bootstrap.

On an Apple silicon Mac, use `./bin/test-integration-vm` to run both suites inside a fresh VM. It requires Tart 2.43.0 already installed under `~/.local/share/mise/installs/tart/2.43.0` and uses Tart's default storage in `~/.tart`. The launcher copies tracked and non-ignored untracked files into the guest. Keep secrets out of that input.

Run `mise run test:integration:destructive` only inside a VM you intend to discard. It runs bootstrap twice and changes the user's home directory and system settings. The VM check cannot tell whether a VM is disposable.

See the [README](README.md) for repository-specific workflows.
