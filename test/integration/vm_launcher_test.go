package integration

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Each fake VM is a directory. Its long-running process stands in for Tart.
const fakeTart = `#!/bin/bash
set -eu
[[ -z ${TART_HOME+x}${TART_NO_AUTO_PRUNE+x} ]] || exit 91
if [[ $1 = run ]]; then
  [[ -d "$HOME/.tart/vms/$2" && $* = "run $2 --no-graphics --no-clipboard --no-audio" ]] || exit 91
fi
echo "$$ $1 $2" >> "$HOME/calls"
scenario=$(cat "$HOME/scenario")
vms=$HOME/.tart/vms
case "$*" in
 clone*)
  mkdir -p "$vms/$3"
  [[ $scenario != collision ]] || exit 42 ;;
 run*) exec sleep 60 ;;
 "exec $2 true")
  [[ $scenario != boot ]] || exit 1
  grep -q " run $2$" "$HOME/calls" ;;
 "exec -i "*" -s")
  [[ $(cat) = "probe only" ]] || exit 46
  [[ $scenario != agent ]] || exit 43
  [[ $scenario = empty ]] || echo 'check-vm: ok' ;;
 "exec -i"*) tar -tf - > "$HOME/archive" ;;
 "exec $2 /bin/bash -c "*)
  /bin/bash -n -c "$5"
  echo ready >> "$HOME/guest"
  case $scenario in
   interrupted) exec sleep 60 ;;
   failure) exit 44 ;;
   replaced) mv "$vms/$2" "$HOME/old"; mkdir "$vms/$2" ;;
  esac ;;
 delete*)
  [[ $scenario != cleanup ]] || exit 45
  rmdir "$vms/$2" ;;
 *) exit 90 ;;
esac
`

func launcherCommand(t *testing.T, home string) []string {
	t.Helper()
	src, err := os.ReadFile("../../bin/test-integration-vm")
	if err != nil {
		t.Fatal(err)
	}
	// Patch only the fixture copy. Never let a changed launcher select the real binary.
	script := string(src)
	for key, val := range map[string]string{
		"HOME_DIR = Dir.home": fmt.Sprintf("HOME_DIR = %q", home),
		"TART = ":             fmt.Sprintf("TART = %q # ", home+"/fake"),
		"TART_SHA256 = ":      fmt.Sprintf("TART_SHA256 = '%x' # ", sha256.Sum256([]byte(fakeTart))),
		"unless RUBY_PLATFORM.include?('arm64') && RUBY_PLATFORM.include?('darwin')": "unless true",
		"BOOT_TIMEOUT = 60": "BOOT_TIMEOUT = 1",
	} {
		if strings.Count(script, key) != 1 {
			t.Fatalf("fixture cannot replace %q", key)
		}
		script = strings.Replace(script, key, val, 1)
	}
	path := home + "/repo/bin/test-integration-vm"
	writeFixture(t, path, []byte(script), 0o700)
	if runtime.GOOS != "darwin" {
		return []string{"ruby", "--disable=rubyopt,gems", path}
	}
	return []string{path}
}

type launcherCase struct {
	name        string
	refused     bool // stops before it calls Tart
	provisioned bool // copies files to the guest and runs the suite
	exit        int
	vms         int // VMs left in the store
}

func TestVMLauncher(t *testing.T) {
	for _, tc := range []launcherCase{
		{name: "success", provisioned: true},
		{name: "concurrent", provisioned: true, vms: 1},
		{name: "interrupted", provisioned: true, exit: 130},
		{name: "failure", provisioned: true, exit: 44},
		{name: "cleanup", provisioned: true, exit: 45, vms: 1},
		{name: "replaced", provisioned: true, exit: 1, vms: 1},
		{name: "collision", exit: 42, vms: 1},
		{name: "boot", exit: 1},
		{name: "agent", exit: 43},
		{name: "empty", exit: 1},
		{name: "linked parent", exit: 1},
		{name: "linked store", refused: true, exit: 1},
		{name: "linked vms", refused: true, exit: 1},
		{name: "missing", refused: true, exit: 1},
		{name: "wrong", refused: true, exit: 1},
	} {
		t.Run(tc.name, tc.run)
	}
}

func (tc launcherCase) run(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	home, err := filepath.EvalSymlinks(t.TempDir())
	must(err)
	put := func(path, body string) { writeFixture(t, filepath.Join(home, path), []byte(body), 0o700) }
	read := func(path string) string { data, _ := os.ReadFile(filepath.Join(home, path)); return string(data) }

	tripwire := "#!/bin/sh\necho unsafe > '" + home + "/unsafe'"
	put("decoy/mise", tripwire)
	put("bash-env", tripwire)
	put("override.rb", "abort 'host startup override ran'")
	put("scenario", tc.name)
	put("inherited/tmp/protect", "sentinel")
	put("repo/test/integration/check-vm", "probe only")
	put("repo/local file", "untracked")
	put("repo/.gitignore", "secret\n")
	put("repo/secret", "ignored")
	put("repo/dir/file", "tracked")
	git := exec.Command("/bin/sh", "-c", "git init -q && git add dir/file")
	git.Dir = home + "/repo"
	git.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1"}
	must(git.Run())
	if tc.name != "missing" {
		put("fake", fakeTart)
	}
	runs := 1
	switch tc.name {
	case "wrong":
		put("fake", tripwire)
	case "linked parent":
		must(os.Rename(home+"/repo/dir", home+"/outside"))
		must(os.Symlink(home+"/outside", home+"/repo/dir"))
	case "linked store":
		must(os.Symlink(home+"/inherited", home+"/.tart"))
	case "linked vms":
		must(os.Mkdir(home+"/.tart", 0o700))
		must(os.Symlink(home+"/inherited", home+"/.tart/vms"))
	case "concurrent":
		runs = 2
		put(".tart/vms/dotfiles-golden-backup/disk.img", "unrelated")
	}

	command := launcherCommand(t, home)
	// Write to a file so Wait can return even if a child keeps stderr open.
	output, err := os.Create(home + "/output")
	must(err)
	defer output.Close()
	launchers := make([]*exec.Cmd, runs)
	for i := range launchers {
		cmd := exec.CommandContext(t.Context(), command[0], command[1:]...)
		cmd.Dir = home + "/repo"
		cmd.Env = []string{
			"HOME=" + home, "PATH=" + home + "/decoy:/usr/bin:/bin",
			"RUBYOPT=-r" + home + "/override.rb", "BASH_ENV=" + home + "/bash-env",
			"TART_HOME=" + home + "/inherited", "TART_NO_AUTO_PRUNE=1", "GIT_DIR=/bad",
		}
		cmd.Stdout, cmd.Stderr = output, output
		must(cmd.Start())
		launchers[i] = cmd
	}
	if tc.name == "interrupted" {
		deadline := time.Now().Add(30 * time.Second)
		for read("guest") == "" && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		must(launchers[0].Process.Signal(os.Interrupt))
	}
	for _, cmd := range launchers {
		_ = cmd.Wait()
		if got := cmd.ProcessState.ExitCode(); got != tc.exit {
			t.Errorf("exit %d, want %d", got, tc.exit)
		}
	}

	calls, archive := read("calls"), read("archive")
	t.Logf("output:\n%s\nTart calls:\n%s", read("output"), calls)
	for call := range strings.Lines(calls) {
		pid, err := strconv.Atoi(strings.Fields(call)[0])
		must(err)
		if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
			t.Errorf("Tart process outlived the launcher (%v): %s", err, call)
		}
	}
	if (calls == "") != tc.refused {
		t.Errorf("want refusal before any Tart call: %t", tc.refused)
	}
	if tc.provisioned {
		if !strings.Contains(archive, "dir/file\n") || !strings.Contains(archive, "local file\n") || strings.Contains(archive, "secret") {
			t.Errorf("wrong files copied:\n%s", archive)
		}
		if got := strings.Count(read("guest"), "ready"); got != runs {
			t.Errorf("guest calls: %d, want %d", got, runs)
		}
	} else if archive != "" || read("guest") != "" {
		t.Error("copied files or started provisioning after refusal")
	}
	if read("unsafe") != "" || read("inherited/tmp/protect") != "sentinel" {
		t.Error("touched the host environment")
	}
	if tc.refused {
		return
	}
	left, err := os.ReadDir(home + "/.tart/vms")
	must(err)
	if len(left) != tc.vms {
		t.Errorf("VMs left: %v, want %d", left, tc.vms)
	}
	if tc.name == "concurrent" && read(".tart/vms/dotfiles-golden-backup/disk.img") != "unrelated" {
		t.Error("changed an unrelated VM")
	}
	if (tc.name == "cleanup" || tc.name == "replaced") != strings.Contains(read("output"), "Cleanup failed") {
		t.Error("wrong cleanup report")
	}
	if (tc.name == "collision" || tc.name == "replaced") && strings.Contains(calls, " delete ") {
		t.Error("attempted to delete a VM the launcher does not own")
	}
}
