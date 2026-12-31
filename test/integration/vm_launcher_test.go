package integration

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const fakeTart = `#!/bin/bash
set -eu
[[ -z ${TART_HOME+x} && -z ${TART_NO_AUTO_PRUNE+x} ]] || exit 91
echo "$*" >> "$HOME/calls"
scenario=$(cat "$HOME/scenario")
case $1 in
 clone)
  mkdir -p "$HOME/.tart/vms/$3"
  [[ $scenario != collision ]] || exit 42 ;;
 run)
  trap 'exit 0' INT TERM
  while :; do sleep 0.05; done ;;
 exec)
  if [[ $3 = /bin/bash && $4 = -c ]]; then
   printf '%s' "$5" > "$HOME/guest"
   /bin/bash -n "$HOME/guest"
   echo ready > "$HOME/ready"
   case $scenario in
    interrupted) exec sleep 30 ;;
    failure) exit 44 ;;
    replaced) mv "$HOME/.tart/vms/$2" "$HOME/.tart/old"; mkdir "$HOME/.tart/vms/$2" ;;
   esac
   exit 0
  fi
  if [[ $2 != -i ]]; then
   [[ $scenario != boot ]] || exit 1
   exit 0
  fi
  if [[ $* = *"tar -xf"* ]]; then
   tar -tf - > "$HOME/archive"
  else
   [[ $(cat) = "probe only" ]] || exit 46
   [[ $scenario != agent ]] || exit 43
   if [[ $scenario != empty ]]; then echo 'check-vm: ok'; fi
  fi ;;
 delete)
  [[ $scenario != cleanup ]] || exit 45
  rmdir "$HOME/.tart/vms/$2" ;;
 *) exit 90 ;;
esac
`

func TestVMLauncher(t *testing.T) {
	src, err := os.ReadFile("../../bin/test-integration-vm")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"success", "collision", "boot", "agent", "empty", "failure", "cleanup", "replaced", "interrupted", "missing", "wrong", "link", "vms-link", "parent", "concurrent"} {
		t.Run(mode, func(t *testing.T) {
			home, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			repo := filepath.Join(home, "repo")
			put := func(path, body string) { writeFixture(t, filepath.Join(home, path), []byte(body), 0700) }
			put("scenario", mode)
			put("repo/test/integration/check-vm", "probe only")
			put("repo/local file", "untracked")
			put("repo/.gitignore", "ignored\n")
			put("repo/ignored", "secret")
			put("repo/dir/file", "original")
			put("inherited/tmp/protect", "sentinel")
			put("decoy/mise", "#!/bin/sh\nexit 91")
			put("trap", "echo unsafe > "+home+"/unsafe")
			put("override.rb", "abort \"host startup override ran\"")
			git := func(args ...string) {
				cmd := exec.Command("/usr/bin/git", args...)
				cmd.Dir = repo
				cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1"}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v", out, err)
				}
			}
			git("init", "-q")
			git("add", "dir/file")
			if mode == "parent" {
				if err := os.Rename(filepath.Join(repo, "dir"), filepath.Join(home, "outside")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(home, "outside"), filepath.Join(repo, "dir")); err != nil {
					t.Fatal(err)
				}
			}
			store := filepath.Join(home, ".tart")
			switch mode {
			case "link", "vms-link":
				target := store
				if mode == "vms-link" {
					if err := os.Mkdir(store, 0755); err != nil {
						t.Fatal(err)
					}
					target = filepath.Join(store, "vms")
				}
				if err := os.Symlink(filepath.Join(home, "inherited"), target); err != nil {
					t.Fatal(err)
				}
				put("fake", fakeTart)
			case "missing":
			case "wrong":
				put("fake", "#!/bin/sh\necho unsafe > \"$HOME/unsafe\"")
			default:
				put("fake", fakeTart)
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
			put("repo/bin/test-integration-vm", script)
			executable := filepath.Join(repo, "bin/test-integration-vm")
			cmd := exec.CommandContext(t.Context(), executable)
			if runtime.GOOS != "darwin" {
				cmd = exec.CommandContext(t.Context(), "ruby", "--disable=rubyopt,gems", executable)
			}
			cmd.Dir = repo
			cmd.Env = []string{"PATH=" + home + "/decoy:/usr/bin:/bin", "RUBYOPT=-r" + home + "/override.rb", "BASH_ENV=" + home + "/trap", "HOME=" + home, "TART_HOME=" + home + "/inherited", "TART_NO_AUTO_PRUNE=1", "GIT_DIR=/bad"}
			var output bytes.Buffer
			cmd.Stdout = &output
			cmd.Stderr = &output
			var other *exec.Cmd
			if mode == "concurrent" {
				put(".tart/vms/dotfiles-golden-backup/disk.img", "unrelated")
				other = exec.CommandContext(t.Context(), cmd.Path, cmd.Args[1:]...)
				other.Dir, other.Env = repo, cmd.Env
				if err := other.Start(); err != nil {
					t.Fatal(err)
				}
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if mode == "interrupted" {
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					if _, err := os.Stat(home + "/ready"); err == nil {
						break
					}
					time.Sleep(20 * time.Millisecond)
				}
				_ = cmd.Process.Signal(os.Interrupt)
			}
			err = cmd.Wait()
			if other != nil {
				if err := other.Wait(); err != nil {
					t.Fatal(err)
				}
			}
			read := func(file string) string { data, _ := os.ReadFile(filepath.Join(home, file)); return string(data) }
			calls := read("calls")
			if (mode == "success" || mode == "concurrent") != (err == nil) {
				t.Fatalf("exit %v: %s\n%s", err, output.String(), calls)
			}
			if read("inherited/tmp/protect") != "sentinel" || read("unsafe") != "" {
				t.Fatal("affected host")
			}
			switch mode {
			case "link", "vms-link", "missing", "wrong":
				if calls != "" {
					t.Fatalf("unexpected Tart calls: %s", calls)
				}
			case "concurrent":
				left, err := os.ReadDir(filepath.Join(store, "vms"))
				if err != nil || len(left) != 1 || read(".tart/vms/dotfiles-golden-backup/disk.img") != "unrelated" || left[0].Name() != "dotfiles-golden-backup" || strings.Count(calls, "delete ") != 2 {
					t.Fatalf("cross-run cleanup: %s %v", calls, err)
				}
			case "collision":
				if cmd.ProcessState.ExitCode() != 42 || strings.Count(calls, "\n") != 1 {
					t.Fatalf("touched collision: %s %s", output.String(), calls)
				}
			case "replaced":
				if strings.Contains(calls, "delete ") || !strings.Contains(calls, "run ") {
					t.Fatalf("incorrect replacement handling: %s", calls)
				}
			default:
				fields := strings.Fields(calls)
				if len(fields) < 4 || !strings.Contains(calls, "run "+fields[2]+" --no-graphics --no-clipboard --no-audio\n") || !strings.HasSuffix(calls, "delete "+fields[2]+"\n") || strings.Count(calls, "delete ") != 1 {
					t.Fatalf("bad lifecycle: %s\n%s", calls, output.String())
				}
				if (mode == "agent" || mode == "empty" || mode == "parent" || mode == "boot") && (read("archive") != "" || read("guest") != "") {
					t.Fatal("copied files or provisioned after refusal")
				}
				if mode == "cleanup" && !strings.Contains(output.String(), "Cleanup failed") {
					t.Fatal("silent cleanup failure")
				}
				if mode == "failure" && cmd.ProcessState.ExitCode() != 44 {
					t.Fatalf("lost guest status: %v", err)
				}
				if mode == "success" && (!strings.Contains(read("archive"), "local file\n") || strings.Contains(read("archive"), "ignored") || !strings.Contains(read("guest"), "mise run test:integration\nexec mise run test:integration:destructive\n")) {
					t.Fatal("wrong guest input")
				}
			}
		})
	}
}
