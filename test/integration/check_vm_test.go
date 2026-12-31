package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckVM(t *testing.T) {
	source, err := os.ReadFile("check-vm")
	if err != nil {
		t.Fatal(err)
	}
	// Redirect only the OS tools in a copy of the script.
	script := strings.NewReplacer(
		"/usr/bin/uname", "./uname",
		"/usr/sbin/sysctl", "./detect",
		"/usr/bin/systemd-detect-virt", "./detect",
	).Replace(string(source))

	for _, tc := range []struct {
		name, system, probe string
		wantVM              bool
	}{
		{"macOS guest", "Darwin", "echo 1", true},
		{"physical Mac", "Darwin", "echo 0", false},
		{"failed probe", "Darwin", "echo 1; exit 1", false},
		{"Linux guest", "Linux", "echo kvm", true},
		{"physical Linux", "Linux", "echo none; exit 1", false},
		{"container on a VM", "Linux", `if [ "$1" = --vm ]; then echo kvm; else echo docker; fi`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFixture(t, filepath.Join(dir, "uname"), []byte("#!/bin/sh\necho "+tc.system+"\n"), 0o755)
			writeFixture(t, filepath.Join(dir, "detect"), []byte("#!/bin/sh\n"+tc.probe+"\n"), 0o755)
			cmd := exec.CommandContext(t.Context(), "/bin/bash", "-p", "-s")
			cmd.Dir = dir
			cmd.Env = []string{}
			cmd.Stdin = strings.NewReader(script)
			output, err := cmd.Output()
			if (err == nil) != tc.wantVM || (string(output) == "check-vm: ok\n") != tc.wantVM {
				t.Fatalf("check-vm returned %q, %v; want VM %t", output, err, tc.wantVM)
			}
		})
	}
}
