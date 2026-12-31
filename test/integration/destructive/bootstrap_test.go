//go:build destructive

// Package destructive holds tests that change packages and machine settings.
// Run it only on a VM that you will discard.
package destructive

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDotfBootstrapTwice(t *testing.T) {
	requireVM(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	checkout, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	checkout, err = filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	mise, err := exec.LookPath("mise")
	if err != nil {
		t.Fatal(err)
	}
	mise, err = filepath.EvalSymlinks(mise)
	if err != nil {
		t.Fatal(err)
	}
	sourceCommand := exec.CommandContext(t.Context(), git, "rev-parse", "--show-toplevel")
	source, err := sourceCommand.Output()
	if err != nil {
		t.Fatal(err)
	}
	repo := strings.TrimSpace(string(source))
	if repo != checkout {
		t.Fatalf("git reports checkout %q, not this checkout %q", repo, checkout)
	}
	globalConfig := filepath.Join(repo, "files", "home", ".config", "mise")
	sourceLock := filepath.Join(globalConfig, "mise.lock")
	lockFilesCommand := exec.CommandContext(t.Context(), git, "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--",
		"files/home/.config/mise/mise.lock", "files/home/.config/mise/locks")
	lockFilesCommand.Dir = repo
	lockFiles, err := lockFilesCommand.Output()
	if err != nil {
		t.Fatal(err)
	}
	globalLocks := make(map[string][]byte)
	for _, name := range strings.Split(strings.TrimSuffix(string(lockFiles), "\x00"), "\x00") {
		path := filepath.Join(repo, name)
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		globalLocks[path] = content
	}
	if _, ok := globalLocks[sourceLock]; !ok {
		t.Fatalf("global lock %s is missing", sourceLock)
	}
	linkPath := filepath.Join(home, ".dotfiles")
	if link, err := os.Readlink(linkPath); err == nil && link != repo {
		t.Fatalf("%s points to %q, not the checkout %q", linkPath, link, repo)
	} else if err != nil && !os.IsNotExist(err) {
		t.Fatalf("cannot inspect %s: %v", linkPath, err)
	}
	chshPath := filepath.Join(home, ".local", "bin", "chsh")
	if runtime.GOOS == "darwin" {
		if link, err := os.Readlink(chshPath); err == nil && link != "/usr/bin/true" {
			t.Fatalf("%s points to %q, not /usr/bin/true", chshPath, link)
		} else if err != nil && !os.IsNotExist(err) {
			t.Fatalf("cannot inspect %s: %v", chshPath, err)
		}
	}
	for _, name := range []string{".bash_profile", ".bashrc", ".docker/config.json", ".gitconfig"} {
		if err := os.Remove(filepath.Join(home, name)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if runtime.GOOS == "darwin" {
		bin := filepath.Join(home, ".local", "bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/usr/bin/true", chshPath); err != nil && !os.IsExist(err) {
			t.Fatal(err)
		}
	}

	env := make(map[string]string)
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok && key != "MISE_SYSTEM_PACKAGES_MANAGERS" {
			env[key] = value
		}
	}
	for key, value := range map[string]string{
		"MISE_AUTO_ENV":  "true",
		"MISE_BIN":       mise,
		"MISE_ENV":       "home",
		"MISE_YES":       "true",
		"MISE_VERBOSE":   "0",
		"CI":             "true",
		"NONINTERACTIVE": "true",
		"DEBUG":          "true",
	} {
		env[key] = value
	}
	if runtime.GOOS == "darwin" {
		env["MISE_SYSTEM_PACKAGES_MANAGERS"] = "brew"
	}
	commandEnv := make([]string, 0, len(env))
	for key, value := range env {
		commandEnv = append(commandEnv, key+"="+value)
	}
	for run := 1; run <= 2; run++ {
		cmd := exec.CommandContext(t.Context(), filepath.Join(repo, "bin", "dotf"), "run")
		cmd.Dir = repo
		cmd.Env = commandEnv
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("dotf run %d failed: %v\n%s", run, err, output)
		}
		if !strings.Contains(string(output), "Tool prerequisites installed") {
			t.Fatalf("dotf run %d lacked completion evidence:\n%s", run, output)
		}
		link, err := os.Readlink(linkPath)
		if err != nil || link != repo {
			t.Fatalf("dotf run %d left dotfiles link %q, %v; want %q", run, link, err, repo)
		}
		if _, err := os.Lstat(filepath.Join(home, ".config", "mise", "config.toml")); err != nil {
			t.Fatalf("dotf run %d did not apply mise config: %v", run, err)
		}
		installedLock := filepath.Join(home, ".config", "mise", "mise.lock")
		resolvedLock, err := filepath.EvalSymlinks(installedLock)
		if err != nil || resolvedLock != sourceLock {
			t.Fatalf("dotf run %d left global lock resolving to %q, %v; want %q", run, resolvedLock, err, sourceLock)
		}
		for path, before := range globalLocks {
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("dotf run %d removed global lock file %s: %v", run, path, err)
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("dotf run %d changed global lock file %s", run, path)
			}
		}
		for _, file := range []string{
			"nit-ci-to-diff/SKILL.md", "nit-ci-to-diff/examples.md",
			"nit-library-source/SKILL.md", "nit-pr-body/SKILL.md",
			"nit-review-pr/SKILL.md", "nit-review-pr/structure.md",
			"nit-what-breaks/SKILL.md", "nit-what-breaks/examples.md",
			"executor/SKILL.md",
		} {
			for _, agent := range []string{".agents", ".claude"} {
				path := filepath.Join(home, agent, "skills", file)
				data, err := os.ReadFile(path)
				if err != nil || len(bytes.TrimSpace(data)) == 0 {
					t.Fatalf("dotf run %d left %s unreadable or empty: %v", run, path, err)
				}
			}
		}
		if runtime.GOOS == "darwin" {
			t.Run(fmt.Sprintf("git_completion_after_run_%d", run), func(t *testing.T) {
				for _, name := range []string{".bash_profile", ".bashrc", ".inputrc", ".config/shell/inits.sh"} {
					installedPath := filepath.Join(home, name)
					installed, err := os.Stat(installedPath)
					if err != nil {
						t.Fatalf("cannot inspect installed shell file %s: %v", installedPath, err)
					}
					sourcePath := filepath.Join(repo, "files", "home", name)
					source, err := os.Stat(sourcePath)
					if err != nil {
						t.Fatalf("cannot inspect checkout shell file %s: %v", sourcePath, err)
					}
					if !os.SameFile(installed, source) {
						t.Fatalf("installed shell file %s does not resolve to checkout source %s", installedPath, sourcePath)
					}
				}
				if err := checkGitCompletion(t.Context(), t.TempDir(), commandEnv); err != nil {
					t.Fatal(err)
				}
			})
			t.Run(fmt.Sprintf("spotlight_exclusions_after_run_%d", run), func(t *testing.T) {
				cmd := exec.CommandContext(t.Context(), mise, "exec", "--", "mdexclude", "list")
				cmd.Dir = home
				cmd.Env = commandEnv
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				excluded, err := cmd.Output()
				if err != nil {
					t.Fatalf("cannot list Spotlight exclusions: %v\n%s", err, stderr.String())
				}
				if strings.TrimSpace(string(excluded)) == "" {
					t.Fatal("bootstrap left no Spotlight exclusions")
				}
				t.Logf("Spotlight excludes:\n%s", excluded)
			})
		}
		t.Logf("dotf run %d completed", run)
	}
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
