# Repository Instructions

These are my dotfiles. See @README.md.

## CI

`mise run lint` runs these `hk.pkl` checks in CI; `hk` also installs Git hooks:

- `betterleaks`: Scans selected text files for secrets.
- `check_case_conflict`: Detects paths that differ only by case.
- `check_executables_have_shebangs`: Checks executable text files for a shebang.
- `check_merge_conflict`: Detects unresolved merge markers.
- `go_fmt`: Checks Go formatting.
- `go_vet`: Vets Go code in the repository module.
- `hk_validate`: Validates the hk config and fails on warnings.
- `jactionlint`: Checks GitHub Actions workflows with the pedantic profile.
- `mise`: Checks project mise config formatting.
- `newlines`: Checks file endings (excluding Alfred).
- `rumdl`: Checks GitHub-flavored Markdown. Keep each paragraph on one line. `mise run lint-fix` joins wrapped prose and preserves explicit line breaks and bare URLs.
- `shellcheck`: Lints shell scripts (excluding Alfred and vendor files).
- `shfmt`: Checks shell formatting (excluding Alfred and vendor files).
- `tombi`: Checks TOML formatting (excluding Tuna's config).
- `trailing_whitespace`: Checks trailing whitespace outside Markdown. rumdl handles Markdown.
- `yamlfmt`: Checks YAML formatting.
