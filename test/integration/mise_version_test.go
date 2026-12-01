package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBootstrapMiseVersion(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	pin, err := os.ReadFile(filepath.Join(repo, "config", "mise.version"))
	if err != nil {
		t.Fatal(err)
	}
	expected := strings.TrimSpace(string(pin))
	for _, tc := range []struct {
		name, local, path, installed, pin string
		wantInstall, wantFailure          bool
	}{
		{name: "matching local CLI", local: expected},
		{name: "matching CI CLI", path: expected},
		{name: "missing CLI", installed: expected, wantInstall: true},
		{name: "older CLI", local: "2000.1.0", installed: expected, wantInstall: true},
		{name: "newer CLI", local: "2999.1.0", installed: expected, wantInstall: true},
		{name: "local takes precedence over CI", local: "2000.1.0", path: expected, installed: expected, wantInstall: true},
		{name: "installer leaves wrong CLI", local: "2000.1.0", installed: "2000.1.0", wantInstall: true, wantFailure: true},
		{name: "installer leaves no CLI", wantInstall: true, wantFailure: true},
		{name: "reject latest", pin: "latest\n", wantFailure: true},
		{name: "reject extra line", pin: expected + "\n\n", wantFailure: true},
		{name: "reject unterminated extra line", pin: expected + "\njunk", wantFailure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := t.TempDir()
			home := filepath.Join(fixture, "home")
			bin := filepath.Join(fixture, "bin")
			log := filepath.Join(fixture, "events")
			if err := os.MkdirAll(filepath.Join(home, ".local", "bin"), 0o755); err != nil {
				t.Fatal(err)
			}
			miseStub := func(version string) string {
				return fmt.Sprintf(`#!/bin/sh
case "$1" in
  --version) echo '%s test-build' ;;
  activate)
    test "$MISE_SELF_UPDATE_AUTO" = false || exit 64
    echo activate >> "$TEST_LOG"
    echo ':'
    ;;
  *) exit 64 ;;
esac
`, version)
			}
			if tc.local != "" {
				writePolicyFixture(t, filepath.Join(home, ".local", "bin", "mise"), miseStub(tc.local))
			}
			if tc.path != "" {
				writePolicyFixture(t, filepath.Join(bin, "mise"), miseStub(tc.path))
			}
			writePolicyFixture(t, filepath.Join(fixture, "installed-mise"), miseStub(tc.installed))
			writePolicyFixture(t, filepath.Join(bin, "curl"), `#!/bin/sh
test "$*" = '-fsSL https://mise.run' || exit 64
cat <<'INSTALLER'
set -eu
test "$MISE_VERSION" = "v$TEST_EXPECTED"
test "$MISE_INSTALL_PATH" = "$HOME/.local/bin/mise"
echo install >> "$TEST_LOG"
if [ "$TEST_INSTALL" = yes ]; then
  cp "$TEST_INSTALL_SOURCE" "$MISE_INSTALL_PATH"
fi
INSTALLER
`)
			fixturePin := string(pin)
			if tc.pin != "" {
				fixturePin = tc.pin
			}
			writePolicyFixture(t, filepath.Join(fixture, "config", "mise.version"), fixturePin)
			cmd := exec.CommandContext(t.Context(), "/bin/bash", "-c", `
set -euo pipefail
source "$1/bin/bootstrap"
DOTFILES_ROOT="$2"
bootstrap_mise
`, "test", repo, fixture)
			install := "no"
			if tc.installed != "" {
				install = "yes"
			}
			cmd.Env = append(os.Environ(), "HOME="+home, "PATH="+bin+":/usr/bin:/bin",
				"LOG_FILE="+filepath.Join(fixture, "debug.log"), "TEST_LOG="+log,
				"TEST_EXPECTED="+expected, "TEST_INSTALL="+install,
				"TEST_INSTALL_SOURCE="+filepath.Join(fixture, "installed-mise"))
			output, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantFailure {
				t.Fatalf("bootstrap error = %v, want failure %v\n%s", err, tc.wantFailure, output)
			}
			events, err := os.ReadFile(log)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if got := strings.Contains(string(events), "install\n"); got != tc.wantInstall {
				t.Fatalf("installer ran = %v, want %v; events %q\n%s", got, tc.wantInstall, events, output)
			}
			if got := strings.Contains(string(events), "activate\n"); got == tc.wantFailure {
				t.Fatalf("activation ran = %v, want %v; events %q", got, !tc.wantFailure, events)
			}
			if tc.wantInstall && tc.wantFailure && !strings.Contains(string(output), "expected mise "+expected) {
				t.Fatalf("missing expected version in error:\n%s", output)
			}
		})
	}
}
