package integration

import (
	"context"
	"os/exec"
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
