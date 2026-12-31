//go:build destructive

// Package destructive holds tests that change packages and machine settings.
// Run it only on a VM that you will discard.
package destructive

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestDotfBootstrapTwice(t *testing.T) {
	requireVM(t)
	bootstrapTwice(t)
}

func requireVM(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "../check-vm")
	cmd.Env = []string{}
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("VM check failed: %v: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	if string(output) != "check-vm: ok\n" {
		t.Fatalf("VM check returned %q", output)
	}
}
