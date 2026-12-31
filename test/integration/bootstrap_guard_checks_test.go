package integration

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

type guardFixture struct {
	guard  bootstrapGuard
	env    map[string]string
	root   string
	marker string
	calls  int
}

const fixtureRunID = "0123456789abcdef0123456789abcdef"

func physicalTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func newGuardFixture(t *testing.T) *guardFixture {
	t.Helper()
	root := physicalTempDir(t)
	home, checkout, grant := filepath.Join(root, "home"), filepath.Join(root, "checkout"), filepath.Join(root, "grant")
	for _, dir := range []string{home, checkout, grant} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".bash_profile", ".docker/config.json"} {
		writeFixture(t, filepath.Join(home, name), []byte("sentinel "+name), 0o600)
	}
	for name, target := range map[string]string{
		".bashrc": "missing-bashrc", ".gitconfig": "missing-gitconfig", ".dotfiles": checkout,
	} {
		if err := os.Symlink(target, filepath.Join(home, name)); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	fixture := &guardFixture{root: root, marker: filepath.Join(grant, "marker")}
	fixture.env = map[string]string{
		bootstrapFlagEnv: "1", bootstrapRunIDEnv: fixtureRunID, bootstrapMarkerEnv: fixture.marker,
	}
	fixture.guard = bootstrapGuard{
		getenv:   func(name string) string { return fixture.env[name] },
		home:     home,
		checkout: checkout,
		uid:      os.Geteuid(),
		now:      func() time.Time { return now },
		checkVM:  func(context.Context) error { return nil },
	}
	fixture.writeMarker(t, fixtureRunID, home, checkout, now.Add(10*time.Minute))
	return fixture
}

func (fixture *guardFixture) writeMarker(t *testing.T, runID, home, checkout string, expires time.Time) {
	t.Helper()
	writeFixture(t, fixture.marker,
		fmt.Appendf(nil, "run=%s\nhome=%s\ncheckout=%s\nmarker=%s\nexpires=%d\n", runID, home, checkout, fixture.marker, expires.Unix()), 0o600)
}

// bootstrap stands in for the destructive test body: it removes only the
// fixture's sentinels, so a guard that wrongly runs it changes the snapshot.
func (fixture *guardFixture) bootstrap() bool {
	fixture.calls++
	for _, name := range []string{".bash_profile", ".bashrc", ".docker/config.json", ".gitconfig"} {
		os.Remove(filepath.Join(fixture.guard.home, name))
	}
	return true
}

func (fixture *guardFixture) snapshot(t *testing.T) map[string]string {
	t.Helper()
	entries := make(map[string]string)
	err := filepath.WalkDir(fixture.root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		content := ""
		switch {
		case entry.Type() == fs.ModeSymlink:
			content, err = os.Readlink(path)
		case entry.Type().IsRegular():
			var data []byte
			data, err = os.ReadFile(path)
			content = string(data)
		}
		entries[path] = entry.Type().String() + content
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func TestBootstrapGuardRefusesUnsafeRuns(t *testing.T) {
	physicalHost := func(context.Context) error { return errors.New("not a virtual machine") }
	replaceMarker := func(content string) func(*testing.T, *guardFixture) {
		return func(t *testing.T, f *guardFixture) { writeFixture(t, f.marker, []byte(content), 0o600) }
	}
	for name, prepare := range map[string]func(*testing.T, *guardFixture){
		"physical host with a valid grant": func(_ *testing.T, f *guardFixture) { f.guard.checkVM = physicalHost },
		"physical host with CI variables": func(_ *testing.T, f *guardFixture) {
			f.guard.checkVM = physicalHost
			f.env["CI"], f.env["GITHUB_ACTIONS"], f.env["RUNNER_ENVIRONMENT"] = "true", "true", "github-hosted"
		},
		"flag only": func(_ *testing.T, f *guardFixture) {
			delete(f.env, bootstrapRunIDEnv)
			delete(f.env, bootstrapMarkerEnv)
		},
		"no flag":          func(_ *testing.T, f *guardFixture) { delete(f.env, bootstrapFlagEnv) },
		"unsupported flag": func(_ *testing.T, f *guardFixture) { f.env[bootstrapFlagEnv] = "true" },
		"malformed matching run ID": func(t *testing.T, f *guardFixture) {
			f.env[bootstrapRunIDEnv] = "bad"
			f.writeMarker(t, "bad", f.guard.home, f.guard.checkout, f.guard.now().Add(time.Minute))
		},
		"marker in checkout": func(t *testing.T, f *guardFixture) {
			f.marker = filepath.Join(f.guard.checkout, "marker")
			f.env[bootstrapMarkerEnv] = f.marker
			f.writeMarker(t, fixtureRunID, f.guard.home, f.guard.checkout, f.guard.now().Add(time.Minute))
		},
		"no run ID":      func(_ *testing.T, f *guardFixture) { delete(f.env, bootstrapRunIDEnv) },
		"no marker path": func(_ *testing.T, f *guardFixture) { delete(f.env, bootstrapMarkerEnv) },
		"missing marker": func(t *testing.T, f *guardFixture) {
			if err := os.Remove(f.marker); err != nil {
				t.Fatal(err)
			}
		},
		"relative marker path": func(_ *testing.T, f *guardFixture) { f.env[bootstrapMarkerEnv] = "marker" },
		"marker path names a home file": func(_ *testing.T, f *guardFixture) {
			f.env[bootstrapMarkerEnv] = filepath.Join(f.guard.home, ".bash_profile")
		},
		"symlinked marker": func(t *testing.T, f *guardFixture) {
			target := filepath.Join(f.root, "target")
			if err := errors.Join(os.Rename(f.marker, target), os.Symlink(target, f.marker)); err != nil {
				t.Fatal(err)
			}
		},
		"symlinked marker directory": func(t *testing.T, f *guardFixture) {
			link := filepath.Join(f.root, "link")
			if err := os.Symlink(filepath.Dir(f.marker), link); err != nil {
				t.Fatal(err)
			}
			f.env[bootstrapMarkerEnv] = filepath.Join(link, "marker")
		},
		"symlinked marker ancestor": func(t *testing.T, f *guardFixture) {
			link := filepath.Join(f.root, "link")
			if err := os.Symlink(f.root, link); err != nil {
				t.Fatal(err)
			}
			f.env[bootstrapMarkerEnv] = filepath.Join(link, "grant", "marker")
		},
		"copied marker": func(t *testing.T, f *guardFixture) {
			copyPath := filepath.Join(f.root, "copy", "marker")
			if err := os.Mkdir(filepath.Dir(copyPath), 0700); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(f.marker)
			if err != nil {
				t.Fatal(err)
			}
			writeFixture(t, copyPath, data, 0600)
			f.env[bootstrapMarkerEnv] = copyPath
		},
		"marker is a directory": func(t *testing.T, f *guardFixture) {
			if err := errors.Join(os.Remove(f.marker), os.Mkdir(f.marker, 0o600)); err != nil {
				t.Fatal(err)
			}
		},
		"readable marker": func(t *testing.T, f *guardFixture) {
			if err := os.Chmod(f.marker, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"shared marker directory": func(t *testing.T, f *guardFixture) {
			if err := os.Chmod(filepath.Dir(f.marker), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"wrong owner":  func(_ *testing.T, f *guardFixture) { f.guard.uid++ },
		"empty marker": replaceMarker(""),
		"unparsable expiry": func(t *testing.T, f *guardFixture) {
			replaceMarker(fmt.Sprintf("run=%s\nhome=%s\ncheckout=%s\nmarker=%s\nexpires=soon\n",
				fixtureRunID, f.guard.home, f.guard.checkout, f.marker))(t, f)
		},
		"trailing marker data": func(t *testing.T, f *guardFixture) {
			content, err := os.ReadFile(f.marker)
			if err != nil {
				t.Fatal(err)
			}
			replaceMarker(string(content)+"extra\n")(t, f)
		},
		"other run": func(t *testing.T, f *guardFixture) {
			f.writeMarker(t, "another-run", f.guard.home, f.guard.checkout, f.guard.now().Add(time.Minute))
		},
		"other home": func(t *testing.T, f *guardFixture) {
			f.writeMarker(t, fixtureRunID, f.root, f.guard.checkout, f.guard.now().Add(time.Minute))
		},
		"other checkout": func(t *testing.T, f *guardFixture) {
			f.writeMarker(t, fixtureRunID, f.guard.home, f.root, f.guard.now().Add(time.Minute))
		},
		"expired": func(t *testing.T, f *guardFixture) {
			f.writeMarker(t, fixtureRunID, f.guard.home, f.guard.checkout, f.guard.now().Add(-time.Second))
		},
		"lifetime too long": func(t *testing.T, f *guardFixture) {
			f.writeMarker(t, fixtureRunID, f.guard.home, f.guard.checkout, f.guard.now().Add(21*time.Minute))
		},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newGuardFixture(t)
			prepare(t, fixture)
			before := fixture.snapshot(t)
			err := fixture.guard.run(t.Context(), fixture.bootstrap)
			if err == nil || errors.Is(err, errBootstrapNotRequested) {
				t.Errorf("guard returned %v, want a refusal", err)
			}
			if fixture.calls != 0 {
				t.Error("guard ran bootstrap")
			}
			if after := fixture.snapshot(t); !maps.Equal(before, after) {
				t.Errorf("refusal changed files\nbefore: %q\nafter: %q", before, after)
			}
		})
	}
}

func TestBootstrapGuardSkipsWithoutRequest(t *testing.T) {
	fixture := newGuardFixture(t)
	fixture.env = map[string]string{"CI": "true", "GITHUB_ACTIONS": "true"}
	if err := fixture.guard.run(t.Context(), fixture.bootstrap); !errors.Is(err, errBootstrapNotRequested) {
		t.Errorf("guard returned %v, want %v", err, errBootstrapNotRequested)
	}
	if fixture.calls != 0 {
		t.Error("guard ran bootstrap")
	}
}

func TestBootstrapGuardAcceptsAGrantOnce(t *testing.T) {
	for name, provider := range map[string]string{"with provider variables": "true", "without provider variables": ""} {
		t.Run(name, func(t *testing.T) {
			fixture := newGuardFixture(t)
			fixture.env["CI"], fixture.env["GITHUB_ACTIONS"] = provider, provider
			if err := fixture.guard.run(t.Context(), fixture.bootstrap); err != nil {
				t.Fatal(err)
			}
			if err := fixture.guard.run(t.Context(), fixture.bootstrap); err == nil {
				t.Error("guard accepted a used grant")
			}
			if fixture.calls != 1 {
				t.Errorf("bootstrap ran %d times, want once", fixture.calls)
			}
		})
	}
}

// fakeCheckVM copies check-vm with its system tools replaced by fakes, so the
// real script needs no test override.
func fakeCheckVM(t *testing.T, osName string, tools map[string]string) string {
	t.Helper()
	source, err := os.ReadFile("check-vm")
	if err != nil {
		t.Fatal(err)
	}
	dir := physicalTempDir(t)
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
			if err := checkVM(t.Context(), script); (err == nil) != test.vm {
				t.Errorf("checkVM returned %v, want VM %t", err, test.vm)
			}
			// The host launcher pipes the script into a guest before it copies the checkout.
			source, err := os.Open(script)
			if err != nil {
				t.Fatal(err)
			}
			defer source.Close()
			cmd := exec.CommandContext(t.Context(), "/bin/bash", "-s")
			cmd.Stdin = source
			output, err := cmd.Output()
			if (err == nil) != test.vm || (string(output) == "check-vm: ok\n") != test.vm {
				t.Errorf("piped check-vm returned %q, %v; want VM %t", output, err, test.vm)
			}
		})
	}
}

func TestCheckVMRequiresPositiveOutput(t *testing.T) {
	script := filepath.Join(t.TempDir(), "check-vm")
	writeFixture(t, script, []byte("#!/bin/sh\nexit 0\n"), 0o755)
	if err := checkVM(t.Context(), script); err == nil {
		t.Error("checkVM accepted a script that reported nothing")
	}
}

// TestRunDisposableHelper is the harmless suite that TestRunDisposable's fake
// mise starts. It puts the real guard in front of an empty bootstrap.
func TestRunDisposableHelper(t *testing.T) {
	result := os.Getenv("RUN_DISPOSABLE_TEST_BOOTSTRAP")
	if result == "" {
		t.Skip("helper process for TestRunDisposable")
	}
	guard, err := newBootstrapGuard()
	if err != nil {
		t.Fatal(err)
	}
	guard.checkVM = func(context.Context) error { return nil }
	if err := guard.run(t.Context(), func() bool { return result == "pass" }); err != nil {
		t.Log(err)
	}
}

func TestRunDisposable(t *testing.T) {
	script, err := os.ReadFile("run-disposable")
	if err != nil {
		t.Fatal(err)
	}
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const runTests = `cd test/integration && exec "$TEST_BINARY" -test.run='^TestRunDisposableHelper$'`
	grants := make(map[string]bool)
	for _, test := range []struct {
		name, checkVM, mise, bootstrap string
		starts, succeeds               bool
	}{
		{"bootstrap passes", "echo 'check-vm: ok'", runTests, "pass", true, true},
		{"second run", "echo 'check-vm: ok'", runTests, "pass", true, true},
		{"bootstrap fails unnoticed", "echo 'check-vm: ok'", runTests, "fail", true, false},
		{"bootstrap is skipped", "echo 'check-vm: ok'", runTests, "", true, false},
		{"bootstrap is missing", "echo 'check-vm: ok'", "exit 0", "", true, false},
		{"suite fails after bootstrap", "echo 'check-vm: ok'", strings.Replace(runTests, "exec ", "", 1) + "\nexit 1", "pass", true, false},
		{"missing VM confirmation", "exit 0", runTests, "pass", false, false},
		{"not a VM", "exit 1", runTests, "pass", false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := physicalTempDir(t)
			checkout, home, bin := filepath.Join(root, "checkout"), filepath.Join(root, "home"), filepath.Join(root, "bin")
			log := filepath.Join(root, "mise.log")
			writeFixture(t, filepath.Join(checkout, "test/integration/run-disposable"), script, 0o755)
			writeFixture(t, filepath.Join(checkout, "test/integration/check-vm"),
				[]byte("#!/bin/sh\n[ -z \"$"+bootstrapFlagEnv+"\" ] || exit 1\n"+test.checkVM+"\n"), 0o755)
			writeFixture(t, filepath.Join(bin, "mise"),
				[]byte("#!/bin/sh\nprintf '%s\\n' \"$*\" \"$"+bootstrapMarkerEnv+"\" \"$"+bootstrapRunIDEnv+"\" >\""+log+"\"\n"+test.mise+"\n"), 0o755)
			if err := os.Mkdir(home, 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), filepath.Join(checkout, "test/integration/run-disposable"))
			cmd.Dir = root
			cmd.Env = []string{
				"PATH=" + bin + ":/usr/bin:/bin", "HOME=" + home,
				"TEST_BINARY=" + testBinary, "RUN_DISPOSABLE_TEST_BOOTSTRAP=" + test.bootstrap,
			}
			output, err := cmd.CombinedOutput()
			if (err == nil) != test.succeeds {
				t.Errorf("run-disposable returned %v, want success %t\n%s", err, test.succeeds, output)
			}
			logged, err := os.ReadFile(log)
			if (err == nil) != test.starts {
				t.Fatalf("mise log: %v, want mise started %t\n%s", err, test.starts, output)
			}
			if !test.starts {
				return
			}
			lines := strings.Split(string(logged), "\n")
			if lines[0] != "run test:integration" {
				t.Errorf("run-disposable called mise %q", lines[0])
			}
			if _, err := os.Lstat(filepath.Dir(lines[1])); !os.IsNotExist(err) {
				t.Errorf("run-disposable left its grant %s: %v", lines[1], err)
			}
			if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(lines[2]) || grants[lines[1]] || grants[lines[2]] {
				t.Errorf("run-disposable issued a malformed or repeated grant %q", lines[1:3])
			}
			grants[lines[1]], grants[lines[2]] = true, true
		})
	}
}
