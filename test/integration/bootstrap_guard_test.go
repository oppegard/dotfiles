package integration

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// run-disposable sets these variables together. It is the only issuer of grants.
const (
	bootstrapFlagEnv        = "DOTFILES_INTEGRATION_DISPOSABLE"
	bootstrapRunIDEnv       = "DOTFILES_INTEGRATION_RUN_ID"
	bootstrapMarkerEnv      = "DOTFILES_INTEGRATION_MARKER"
	bootstrapMarkerLifetime = 20 * time.Minute
)

var errBootstrapNotRequested = errors.New("bootstrap was not requested")

// bootstrapGuard decides whether this process may run the destructive
// bootstrap test. Home and checkout are physical paths.
type bootstrapGuard struct {
	getenv   func(string) string
	home     string
	checkout string
	uid      int
	now      func() time.Time
	checkVM  func(context.Context) error
}

func newBootstrapGuard() (bootstrapGuard, error) {
	home, homeErr := os.UserHomeDir()
	directory, directoryErr := os.Getwd()
	if err := errors.Join(homeErr, directoryErr); err != nil {
		return bootstrapGuard{}, err
	}
	home, homeErr = filepath.EvalSymlinks(home)
	directory, directoryErr = filepath.EvalSymlinks(directory)
	if err := errors.Join(homeErr, directoryErr); err != nil {
		return bootstrapGuard{}, err
	}
	return bootstrapGuard{
		getenv:   os.Getenv,
		home:     home,
		checkout: filepath.Join(directory, "..", ".."),
		uid:      os.Geteuid(),
		now:      time.Now,
		checkVM: func(ctx context.Context) error {
			return checkVM(ctx, filepath.Join(directory, "check-vm"))
		},
	}, nil
}

// run calls bootstrap at most once per grant. It never removes anything: it
// adds "consumed" beside a valid marker before bootstrap, and "completed"
// after bootstrap reports success. run-disposable requires "completed".
func (guard bootstrapGuard) run(ctx context.Context, bootstrap func() bool) error {
	flag, runID, marker := guard.getenv(bootstrapFlagEnv), guard.getenv(bootstrapRunIDEnv), guard.getenv(bootstrapMarkerEnv)
	if flag == "" && runID == "" && marker == "" {
		return errBootstrapNotRequested
	}
	if flag != "1" || runID == "" || marker == "" {
		return errors.New("bootstrap request is incomplete; use test/integration/run-disposable on a disposable VM")
	}
	if err := guard.checkVM(ctx); err != nil {
		return err
	}
	if err := guard.checkMarker(marker, runID); err != nil {
		return fmt.Errorf("bootstrap marker %s: %w", marker, err)
	}
	grant := filepath.Dir(marker)
	if err := createPrivate(filepath.Join(grant, "consumed"), runID); err != nil {
		return fmt.Errorf("cannot consume the bootstrap marker: %w", err)
	}
	if !bootstrap() {
		return errors.New("bootstrap failed")
	}
	return createPrivate(filepath.Join(grant, "completed"), runID)
}

func (guard bootstrapGuard) checkMarker(marker, runID string) error {
	if _, err := hex.DecodeString(runID); len(runID) != 32 || err != nil {
		return errors.New("invalid run ID")
	}
	if filepath.Base(marker) != "marker" || strings.HasPrefix(marker, guard.checkout+string(filepath.Separator)) {
		return errors.New("expected a marker outside the checkout")
	}
	physical, err := filepath.EvalSymlinks(marker)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(marker) || physical != marker {
		return errors.New("path is not absolute and physical")
	}
	if err := guard.checkPrivate(filepath.Dir(marker), fs.ModeDir|0o700); err != nil {
		return err
	}
	if err := guard.checkPrivate(marker, 0o600); err != nil {
		return err
	}
	content, err := os.ReadFile(marker)
	if err != nil {
		return err
	}
	binding := fmt.Sprintf("run=%s\nhome=%s\ncheckout=%s\nmarker=%s\nexpires=", runID, guard.home, guard.checkout, marker)
	expiry, bound := strings.CutPrefix(string(content), binding)
	expiry, terminated := strings.CutSuffix(expiry, "\n")
	if !bound || !terminated {
		return errors.New("content does not match this run, home, and checkout")
	}
	expires, err := strconv.ParseInt(expiry, 10, 64)
	if err != nil {
		return err
	}
	if remaining := time.Unix(expires, 0).Sub(guard.now()); remaining <= 0 || remaining > bootstrapMarkerLifetime {
		return fmt.Errorf("remaining lifetime %s is outside 0 to %s", remaining, bootstrapMarkerLifetime)
	}
	return nil
}

func (guard bootstrapGuard) checkPrivate(path string, mode fs.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if got := info.Mode() & (fs.ModeType | fs.ModePerm); got != mode {
		return fmt.Errorf("%s has mode %s, want %s", path, got, mode)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != guard.uid {
		return fmt.Errorf("%s has the wrong owner", path)
	}
	return nil
}

// createPrivate fails if path exists, which makes a grant single-use.
func createPrivate(path, runID string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.WriteString(runID + "\n")
	return errors.Join(err, file.Close())
}

func checkVM(ctx context.Context, script string) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, script)
	cmd.Env = []string{}
	cmd.WaitDelay = time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("VM check failed: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}
	if string(output) != "check-vm: ok\n" {
		return fmt.Errorf("VM check returned %q", output)
	}
	return nil
}
