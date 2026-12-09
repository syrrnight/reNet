//go:build darwin

package platform

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// RequestUpdate is used only by Linux, where package installation needs a policykit helper.
func RequestUpdate(string) error { return errors.New("the update helper is only used on Linux") }
func NeedsUpdateElevation() bool { return false }

// InstallUpdate applies the architecture-specific package, then refreshes the root-owned copy from
// which the tray was launched. A package install alone would miss older installs under /usr/local.
func InstallUpdate(path string, _ bool) error {
	if !IsAdmin() {
		return errors.New("the macOS updater must run with administrator rights")
	}
	if out, err := exec.Command("/usr/sbin/installer", "-pkg", path, "-target", "/").CombinedOutput(); err != nil {
		return fmt.Errorf("install macOS update: %s", strings.TrimSpace(string(out)))
	}
	installed := InstalledExe()
	current, err := os.Executable()
	if err != nil {
		return err
	}
	current, err = filepath.EvalSymlinks(current)
	if err != nil {
		return err
	}
	if current != installed {
		if !rootFile(current) {
			return errors.New("reNet was started from a copy this installer does not own; run `sudo renet install` first")
		}
		if err := copyInstalled(installed, current); err != nil {
			return err
		}
	}
	return nil
}

// RestartAfterUpdate starts the updated tray after the current process releases its lock and TUN.
func RestartAfterUpdate() error {
	exe := InstalledExe()
	script := fmt.Sprintf("while kill -0 %d 2>/dev/null; do sleep 0.2; done; exec %s tray", os.Getpid(), shQuote(exe))
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func copyInstalled(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := rootOnly(filepath.Dir(dst)); err != nil {
		return err
	}
	tmp := dst + ".update"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Chown(0, 0); err != nil {
		out.Close()
		return err
	}
	if err := out.Chmod(0o755); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
