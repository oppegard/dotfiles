package integration

import (
	"errors"
	"fmt"
	"go/build"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeCheckVM copies check-vm with its system tools replaced by fakes, so the
// real script needs no test override.
func fakeCheckVM(t *testing.T, osName string, tools map[string]string) string {
	t.Helper()
	source, err := os.ReadFile("check-vm")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	content := string(source)
	replace := func(old, replacement string) {
		if !strings.Contains(content, old) {
			t.Fatalf("check-vm does not use %q", old)
		}
		content = strings.ReplaceAll(content, old, replacement)
	}
	bodies := map[string]string{
		"/usr/bin/uname":               "echo " + osName,
		"/usr/sbin/sysctl":             "exit 1",
		"/usr/bin/systemd-detect-virt": "exit 1",
	}
	maps.Copy(bodies, tools)
	for tool, body := range bodies {
		fake := filepath.Join(dir, filepath.Base(tool))
		replace(tool, fake)
		if body != "missing" {
			writeFixture(t, fake, []byte("#!/bin/sh\n"+body+"\n"), 0o755)
		}
	}
	replace("probe_seconds=10", "probe_seconds=1")
	path := filepath.Join(dir, "check-vm")
	writeFixture(t, path, []byte(content), 0o755)
	return path
}

func TestCheckVM(t *testing.T) {
	const sysctl, detect = "/usr/sbin/sysctl", "/usr/bin/systemd-detect-virt"
	virt := func(vm, any string) map[string]string {
		return map[string]string{detect: fmt.Sprintf(`if [ "$1" = --vm ]; then %s; else %s; fi`, vm, any)}
	}
	for name, test := range map[string]struct {
		os    string
		tools map[string]string
		vm    bool
	}{
		"macOS guest": {"Darwin", map[string]string{
			sysctl: `[ "$*" = "-n kern.hv_vmm_present" ] && echo 1`}, true},
		"physical Mac":              {"Darwin", map[string]string{sysctl: "echo 0"}, false},
		"macOS unexpected output":   {"Darwin", map[string]string{sysctl: "echo 11"}, false},
		"macOS empty output":        {"Darwin", map[string]string{sysctl: "exit 0"}, false},
		"macOS probe error":         {"Darwin", map[string]string{sysctl: "echo 1; exit 1"}, false},
		"macOS probe missing":       {"Darwin", map[string]string{sysctl: "missing"}, false},
		"macOS probe timeout":       {"Darwin", map[string]string{sysctl: "echo 1; exec sleep 30"}, false},
		"Linux guest":               {"Linux", virt("echo kvm", "echo kvm"), true},
		"physical Linux":            {"Linux", virt("echo none; exit 1", "echo none; exit 1"), false},
		"Linux none with success":   {"Linux", virt("echo none", "echo none"), false},
		"container on a VM":         {"Linux", virt("echo kvm", "echo docker"), false},
		"Linux empty output":        {"Linux", virt("exit 0", "exit 0"), false},
		"Linux unexpected output":   {"Linux", virt("echo 'two words'", "echo 'two words'"), false},
		"Linux default probe error": {"Linux", virt("echo kvm", "echo kvm; exit 1"), false},
		"Linux probe missing":       {"Linux", map[string]string{detect: "missing"}, false},
		"Linux probe timeout":       {"Linux", virt("echo kvm", "echo kvm; exec sleep 30"), false},
		"other OS":                  {"FreeBSD", nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			script := fakeCheckVM(t, test.os, test.tools)
			source, err := os.Open(script)
			if err != nil {
				t.Fatal(err)
			}
			defer source.Close()
			// The host launcher pipes the script into a guest before it copies the checkout.
			piped := exec.CommandContext(t.Context(), "/bin/bash", "-s")
			piped.Stdin = source
			for form, cmd := range map[string]*exec.Cmd{
				"executed": exec.CommandContext(t.Context(), script),
				"piped":    piped,
			} {
				cmd.Env = []string{}
				output, err := cmd.Output()
				if (err == nil) != test.vm || (string(output) == "check-vm: ok\n") != test.vm {
					t.Errorf("%s check-vm returned %q, %v; want VM %t", form, output, err, test.vm)
				}
			}
		})
	}
}

func TestDestructivePackageNeedsItsTag(t *testing.T) {
	_, err := build.ImportDir("destructive", 0)
	if _, excluded := errors.AsType[*build.NoGoError](err); !excluded {
		t.Errorf("an untagged build includes the destructive package: %v", err)
	}
}

// TestDestructiveGuard builds the real guard beside a harmless canary, so the
// destructive tests are never compiled here.
func TestDestructiveGuard(t *testing.T) {
	guard, err := os.ReadFile("destructive/suite_test.go")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "destructive")
	binary := filepath.Join(root, "guarded.test")
	writeFixture(t, filepath.Join(root, "go.mod"), []byte("module fixture\n\ngo 1.27\n"), 0o644)
	writeFixture(t, filepath.Join(dir, "suite_test.go"), guard, 0o644)
	writeFixture(t, filepath.Join(dir, "canary_test.go"), []byte(`//go:build destructive

package destructive

import (
	"os"
	"testing"
)

func bootstrapTwice(t *testing.T) {
	if err := os.WriteFile("ran", nil, 0o600); err != nil {
		t.Fatal(err)
	}
}
`), 0o644)
	compile := exec.CommandContext(t.Context(), "go", "test", "-c", "-tags=destructive", "-o", binary, ".")
	compile.Dir = dir
	if output, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("cannot build the guard: %v\n%s", err, output)
	}
	for name, test := range map[string]struct {
		probe string
		runs  bool
	}{
		"VM":                    {"echo 'check-vm: ok'", true},
		"inherited environment": {"[ -z \"$GUARD_CANARY\" ] && echo 'check-vm: ok'", true},
		"not a VM":              {"echo 'not a VM' >&2; exit 1", false},
		"failure after output":  {"echo 'check-vm: ok'; exit 1", false},
		"no output":             {"exit 0", false},
		"extra output":          {"echo 'check-vm: ok'; echo extra", false},
		"missing probe":         {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			dir := filepath.Join(root, "destructive")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if test.probe != "" {
				writeFixture(t, filepath.Join(root, "check-vm"), []byte("#!/bin/sh\n"+test.probe+"\n"), 0o755)
			}
			cmd := exec.CommandContext(t.Context(), binary)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GUARD_CANARY=1")
			output, err := cmd.CombinedOutput()
			if (err == nil) != test.runs {
				t.Errorf("guarded tests returned %v, want success %t\n%s", err, test.runs, output)
			}
			if _, err := os.Stat(filepath.Join(dir, "ran")); (err == nil) != test.runs {
				t.Errorf("canary ran: %t, want %t", err == nil, test.runs)
			}
		})
	}
}
