//go:build windows

package platform

import (
	"fmt"
	"os/exec"
	"syscall"
)

// RequestUpdate is used only by Linux, where package installation needs a policykit helper.
func RequestUpdate(string) error { return fmt.Errorf("the update helper is only used on Linux") }
func NeedsUpdateElevation() bool { return false }

// InstallUpdate runs the verified installer. Its own shutdown and post-install steps replace and
// restart the tray process, so this process should return to the menu loop and quit immediately.
func InstallUpdate(path string, lookupISP bool) error {
	args := []string{"/SILENT", "/SUPPRESSMSGBOXES", "/NORESTART"}
	if lookupISP {
		args = append(args, "/MERGETASKS=ispnames")
	} else {
		args = append(args, "/MERGETASKS=!ispnames")
	}
	cmd := exec.Command(path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("run reNet installer: %w", err)
	}
	return nil
}

// RestartAfterUpdate is handled by the Windows installer after it replaces the running tray.
func RestartAfterUpdate() error { return nil }
