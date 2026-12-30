package integration

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// writeFixture holds ForkLock because a parallel test that forks mid-write
// inherits the open file, and Linux then refuses to execute it (ETXTBSY).
func writeFixture(t *testing.T, path string, contents []byte, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, contents, mode)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
}

func copyTrackedFiles(t *testing.T, source, dest, nulSeparatedNames string) {
	t.Helper()
	for _, name := range strings.Split(strings.TrimSuffix(nulSeparatedNames, "\x00"), "\x00") {
		if name == "" {
			continue
		}
		from := filepath.Join(source, name)
		to := filepath.Join(dest, name)
		info, err := os.Lstat(from)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			t.Fatalf("tracked path %q is not a regular file", name)
		}
		contents, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, to, contents, info.Mode().Perm())
	}
}
