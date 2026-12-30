package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLintDotfilesRejectsPlatformConflict(t *testing.T) {
	t.Parallel()
	mise, err := exec.LookPath("mise")
	if err != nil {
		t.Fatal(err)
	}
	mise, err = filepath.EvalSymlinks(mise)
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	repo := filepath.Join(temp, "repo")
	run := func(dir, program string, args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), program, args...)
		cmd.Dir = dir
		cmd.Env = []string{
			"PATH=" + filepath.Dir(mise) + ":/usr/bin:/bin:/usr/sbin:/sbin",
			"HOME=" + filepath.Join(temp, "home"),
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL=/dev/null",
			"TMPDIR=" + temp,
			"LC_ALL=C",
		}
		output, err := cmd.CombinedOutput()
		return string(output), err
	}
	mustRun := func(dir, program string, args ...string) string {
		t.Helper()
		output, err := run(dir, program, args...)
		if err != nil {
			t.Fatalf("%s %v failed: %v\n%s", program, args, err, output)
		}
		return output
	}
	source := strings.TrimSpace(mustRun(".", "git", "rev-parse", "--show-toplevel"))
	copyTrackedFiles(t, source, repo, mustRun(source, "git", "ls-files", "-z"))
	mustRun(repo, "git", "init", "--initial-branch=main")

	lint := filepath.Join(repo, "bin", "lint-dotfiles")
	mustRun(repo, lint)

	probe := ".local/bin/lint-dotfiles-probe"
	writeFixture(t, filepath.Join(repo, "files", "home", probe), []byte("#!/bin/sh\n"), 0o755)
	declaration := `"~/` + probe + `" = "~/.dotfiles/files/home/` + probe + "\"\n"
	table := "\n[dotfiles]\n"
	for _, pair := range [][2]string{{"macos", "linux"}, {"linux", "macos"}} {
		platform, other := pair[0], pair[1]
		config := filepath.Join(repo, "files", "home", ".config", "mise", "config."+platform+".toml")
		original, err := os.ReadFile(config)
		if err != nil {
			t.Fatal(err)
		}
		contents := "\n" + string(original)
		if count := strings.Count(contents, table); count != 1 {
			t.Fatalf("config.%s.toml has %d [dotfiles] tables, want 1", platform, count)
		}
		conflicting := strings.Replace(contents, table, table+declaration, 1)[1:]
		writeFixture(t, config, []byte(conflicting), 0o644)

		output, err := run(repo, lint)
		if err == nil {
			t.Fatalf("lint accepted a conflicting %s declaration:\n%s", platform, output)
		}
		requireText(t, output, "failed for "+platform, "conflicting dotfile declarations", probe)
		if strings.Contains(output, "failed for "+other) {
			t.Fatalf("lint blamed %s for a %s-only conflict:\n%s", other, platform, output)
		}
		writeFixture(t, config, original, 0o644)
	}
}
