//go:build linux

package platform

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// RequestUpdate asks the desktop policy agent to run the built-in updater with administrator
// rights. The elevated command downloads the release itself; it never trusts a user-writable file.
func RequestUpdate(tag string) error {
	if !safeUpdateTag(tag) {
		return errors.New("invalid release tag")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	pkexec, err := exec.LookPath("pkexec")
	if err != nil {
		return errors.New("pkexec is required to install an update; run the tray with CAP_NET_ADMIN and keep pkexec installed")
	}
	cmd := exec.Command(pkexec, exe, "update", "apply", tag)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("update helper: %w", err)
	}
	return nil
}

// NeedsUpdateElevation reports whether the current Linux tray needs policykit for a system install.
func NeedsUpdateElevation() bool { return os.Geteuid() != 0 }

// InstallUpdate replaces the running Linux executable from the verified universal release archive.
// It is called only by `update apply`, which policykit runs as root after the user approves.
func InstallUpdate(archive string, _ bool) error {
	if os.Geteuid() != 0 {
		return errors.New("the update installer must run as root")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	if strings.HasPrefix(exe, "/nix/store/") {
		return errors.New("NixOS manages this copy; update it with Nix")
	}
	parent := filepath.Dir(exe)
	if err := rootOnly(parent); err != nil {
		return fmt.Errorf("refusing to replace %s: %w", exe, err)
	}
	fi, err := os.Lstat(exe)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.Mode().IsRegular() || !ok || st.Uid != 0 {
		return errors.New("the installed reNet executable is not a root-owned regular file")
	}

	arch := runtimeArch()
	entry := "linux/" + arch + "/renet"
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer in.Close()
	gz, err := gzip.NewReader(in)
	if err != nil {
		return fmt.Errorf("open Linux update bundle: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var payload io.Reader
	var payloadSize int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if h.Name == entry {
			if h.Typeflag != tar.TypeReg || h.Size <= 0 || h.Size > 100<<20 {
				return errors.New("the Linux update bundle contains an invalid executable")
			}
			payload = tr
			payloadSize = h.Size
			break
		}
	}
	if payload == nil {
		return fmt.Errorf("the Linux update bundle does not contain %s", entry)
	}
	tmp, err := os.CreateTemp(parent, ".renet-update-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	written, err := io.Copy(tmp, payload)
	if err != nil {
		tmp.Close()
		return err
	}
	if written != payloadSize {
		tmp.Close()
		return fmt.Errorf("the Linux update bundle executable is truncated: got %d bytes, expected %d", written, payloadSize)
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chown(0, 0); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if setcap, err := exec.LookPath("setcap"); err == nil {
		if out, err := exec.Command(setcap, "cap_net_admin,cap_net_raw+ep", tmpPath).CombinedOutput(); err != nil {
			return fmt.Errorf("restore network capabilities: %s", strings.TrimSpace(string(out)))
		}
	} else {
		return errors.New("setcap is required to update this Linux installation; install libcap")
	}
	return os.Rename(tmpPath, exe)
}

// RestartAfterUpdate starts the newly installed executable after this tray has released its TUN lock.
func RestartAfterUpdate() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return startAfterExit(exe, os.Getpid())
}

func startAfterExit(exe string, pid int) error {
	// The child inherits the desktop session, then execs the newly replaced binary after this one exits.
	script := fmt.Sprintf("while kill -0 %d 2>/dev/null; do sleep 0.2; done; exec %s tray", pid, shellQuote(exe))
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func rootOnly(dir string) error {
	for d := dir; d != "/"; d = filepath.Dir(d) {
		fi, err := os.Stat(d)
		if err != nil {
			return err
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 || fi.Mode().Perm()&0o022 != 0 {
			return fmt.Errorf("%s is not protected from non-root writes", d)
		}
	}
	return nil
}

func safeUpdateTag(tag string) bool {
	if len(tag) < 2 || tag[0] != 'v' {
		return false
	}
	for _, r := range tag[1:] {
		if r != '.' && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func runtimeArch() string {
	return runtime.GOARCH
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
