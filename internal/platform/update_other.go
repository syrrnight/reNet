//go:build !windows && !linux && !darwin

package platform

import "errors"

func NeedsUpdateElevation() bool { return true }

func RequestUpdate(string) error {
	return errors.New("in-app updates are unavailable on this platform")
}
func InstallUpdate(string, bool) error {
	return errors.New("in-app updates are unavailable on this platform")
}
func RestartAfterUpdate() error { return errors.New("in-app updates are unavailable on this platform") }
