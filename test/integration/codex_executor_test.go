package integration

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodexExecutorLoadedResume(t *testing.T) {
	for _, tool := range []string{"codex", "bun", "python3"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("loaded resume test requires %s", tool)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "../codex_executor_resume_test.py")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Codex loaded resume failed: %v\n%s", err, output)
	}
}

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
	config := filepath.Join(home, ".config", "mise")
	if err := os.MkdirAll(config, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "files", "home", ".config", "mise", "config.toml"), filepath.Join(config, "config.toml")); err != nil {
		t.Fatal(err)
	}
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
	var configHooks struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command, OnFailure string
				Timeout            int
				Async              bool
			}
		}
	}
	if err := json.Unmarshal([]byte(hooks), &configHooks); err != nil {
		t.Fatal(err)
	}
	start := configHooks.Hooks["SessionStart"]
	if len(start) != 1 || len(start[0].Hooks) != 1 || !strings.Contains(start[0].Hooks[0].Command, "rex __internal session-start --agent codex") {
		t.Fatalf("expected only rex on startup:\n%s", hooks)
	}
	submit := configHooks.Hooks["UserPromptSubmit"]
	if len(submit) != 1 || len(submit[0].Hooks) != 1 {
		t.Fatalf("missing Executor prompt check:\n%s", hooks)
	}
	gate := submit[0].Hooks[0]
	if !strings.Contains(gate.Command, "executor/scripts/check-codex.mjs") || gate.Timeout != 5 || gate.OnFailure != "block" || gate.Async {
		t.Fatalf("expected synchronous blocking check with five-second limit: %+v", gate)
	}
}
