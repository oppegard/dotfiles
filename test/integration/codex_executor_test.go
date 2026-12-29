package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexExecutorMerge(t *testing.T) {
	mise, err := exec.LookPath("mise")
	if err != nil {
		t.Fatal(err)
	}
	source, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, filepath.Join(home, ".dotfiles")); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(filepath.Join(source, "files", "home", ".config", "mise", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	// Keep the real [dotfiles] table and leave out tools, hooks and services.
	_, dotfiles, found := strings.Cut(string(contents), "\n[dotfiles]\n")
	dotfiles, _, ended := strings.Cut(dotfiles, "\n[tools]\n")
	if !found || !ended {
		t.Fatal("global mise config has no [dotfiles] table before [tools]")
	}
	config := filepath.Join(home, ".config", "mise")
	writePolicyFixture(t, filepath.Join(config, "config.toml"), "[settings]\nexperimental = true\n\n[dotfiles]\n"+dotfiles)
	target := filepath.Join(home, ".codex", "config.toml")
	before := `# Written by Codex.
model = "fixture-model"

[mcp_servers.executor]
url = "http://localhost:4400/mcp"
enabled = false
startup_readiness = "catalog"

[mcp_servers.nit]
command = "nit" # Keep this comment.

[profiles.work]
model = "fixture-work-model"

[projects."/fixture"]
trust_level = "trusted"

[hooks.state."fixture:session_start:0:0"]
trusted_hash = "fixture-hash"
`
	writePolicyFixture(t, target, before)
	for range 2 {
		cmd := exec.CommandContext(t.Context(), mise, "-C", home, "dot", "apply", "--yes", "~/.codex/config.toml/executor", "~/.codex/hooks.json")
		cmd.Env = []string{
			"HOME=" + home, "PATH=/usr/bin:/bin", "MISE_CONFIG_DIR=" + config, "MISE_OFFLINE=1", "MISE_EXPERIMENTAL=1",
			"MISE_TRUSTED_CONFIG_PATHS=" + home + ":" + source,
		}
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("mise dot apply failed: %v\n%s", err, output)
		}
		want := strings.Replace(before, "enabled = false\nstartup_readiness = \"catalog\"\n",
			"enabled = true\nstartup_readiness = \"connection\"\nrequired = true\nstartup_timeout_sec = 5\n", 1)
		if got := readPolicyLog(t, target); got != want {
			t.Fatalf("Codex config after merge:\n%s\nwant:\n%s", got, want)
		}
	}
	hooks := readPolicyLog(t, filepath.Join(home, ".codex", "hooks.json"))
	if !strings.Contains(hooks, "rex __internal session-start --agent codex") || strings.Contains(hooks, "executor") {
		t.Fatalf("Codex hooks must keep rex and drop the Executor warning:\n%s", hooks)
	}
}
