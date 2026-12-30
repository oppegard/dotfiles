package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type claudeTest struct {
	home, bin string
}

func newClaudeTest(t *testing.T) claudeTest {
	t.Helper()
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bash, filepath.Join(bin, "bash")); err != nil {
		t.Fatal(err)
	}
	return claudeTest{home: home, bin: bin}
}

func (fixture claudeTest) stub(t *testing.T, source string) {
	t.Helper()
	writePolicyFixture(t, filepath.Join(fixture.bin, "claude"), "#!/usr/bin/env bash\nset -eu\n"+source+"\n")
}

func (fixture claudeTest) run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join("..", "..", "mise", "tasks", "daily", "check-claude"), args...)
	cmd.Env = []string{
		"HOME=" + fixture.home,
		"PATH=" + fixture.bin,
		"ANTHROPIC_API_KEY=test-api-key",
		"CLAUDE_CODE_OAUTH_TOKEN=test-oauth-token",
		"CLAUDE_CONFIG_DIR=" + filepath.Join(fixture.home, "claude-config"),
		"ANTHROPIC_MODEL=test-model",
	}
	cmd.Stdin = strings.NewReader("stdin must not reach Claude\n")
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("command exceeded test deadline: %v\n%s", ctx.Err(), output)
	}
	return string(output), err
}

func TestClaudeCheckRequest(t *testing.T) {
	t.Parallel()
	fixture := newClaudeTest(t)
	fixture.stub(t, `
if IFS= read -r line; then
  echo 'Claude received stdin' >&2
  exit 2
fi
printf '%s\0' "$@" > "$HOME/args"
printf '%s\n' "$ANTHROPIC_API_KEY" "$CLAUDE_CODE_OAUTH_TOKEN" "$CLAUDE_CONFIG_DIR" "$ANTHROPIC_MODEL" > "$HOME/auth"
printf 'OK\n'
`)
	output, err := fixture.run(t)
	if err != nil || output != "Claude is ready.\n" {
		t.Fatalf("readiness check failed: %v\n%s", err, output)
	}
	args := readPolicyLog(t, filepath.Join(fixture.home, "args"))
	// Loading the user's MCP servers in a short-lived run can lose a rotated refresh token.
	if !strings.Contains(args, "--strict-mcp-config\x00--mcp-config\x00{\"mcpServers\":{}}\x00") {
		t.Fatalf("Claude may load the user's MCP servers: %q", args)
	}
	auth, err := os.ReadFile(filepath.Join(fixture.home, "auth"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "test-api-key\ntest-oauth-token\n" + filepath.Join(fixture.home, "claude-config") + "\ntest-model\n"; string(auth) != want {
		t.Fatalf("Claude did not inherit the caller's authentication and model environment: %q", auth)
	}
}

func TestClaudeCheckFailures(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, source string
		args         []string
		want         []string
	}{
		{name: "request failure", source: "echo 'Authentication failed.'; echo 'Token refresh failed.' >&2; exit 7", want: []string{"status 7", "Authentication failed.", "Token refresh failed."}},
		{name: "nonzero OK", source: "echo OK; exit 1", want: []string{"status 1", "OK"}},
		{name: "unexpected reply", source: "echo 'Login required.'; echo 'Request diagnostic.' >&2", want: []string{"expected OK", "Login required.", "Request diagnostic."}},
		{name: "empty reply", source: ":", want: []string{"expected OK"}},
		{name: "unexpected arguments", source: "echo 'Unexpected invocation'", args: []string{"--timeout", "1"}, want: []string{"Usage: check-claude"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			fixture := newClaudeTest(t)
			fixture.stub(t, test.source)
			output, err := fixture.run(t, test.args...)
			if err == nil || strings.Contains(output, "Claude is ready.") || strings.Contains(output, "Unexpected invocation") {
				t.Fatalf("check should fail: %v\n%s", err, output)
			}
			for _, want := range test.want {
				if !strings.Contains(output, want) {
					t.Errorf("failure lacks %q:\n%s", want, output)
				}
			}
		})
	}
}
