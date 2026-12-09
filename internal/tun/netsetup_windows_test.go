package tun

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

func TestParseStrongHostRestoreValidatesEveryField(t *testing.T) {
	for _, tc := range []struct {
		line string
		ok   bool
	}{
		{"ipv4 14 weakhostsend=enabled forwarding=disabled", true},
		{"ipv6 7 weakhostsend=disabled forwarding=enabled", true},
		{"ipv5 14 weakhostsend=enabled forwarding=disabled", false},
		{"ipv4 14;whoami weakhostsend=enabled forwarding=disabled", false},
		{"ipv4 14 weakhostsend=enabled&whoami forwarding=disabled", false},
		{"ipv4 14 weakhostsend=enabled forwarding=enabled extra", false},
	} {
		if _, _, _, _, ok := parseStrongHostRestore(tc.line); ok != tc.ok {
			t.Errorf("parseStrongHostRestore(%q) ok = %v, want %v", tc.line, ok, tc.ok)
		}
	}
}

// RpcSs always starts automatically, so enableService must only read it, which needs no admin.
// TestNetSetupRepairLive covers the repair itself.
func TestEnableServiceLeavesEnabledServiceAlone(t *testing.T) {
	repaired, err := enableService("RpcSs")
	if err != nil || repaired {
		t.Fatalf("enableService(RpcSs) = %v, %v; want false, nil", repaired, err)
	}
}

func TestEnableServiceMissing(t *testing.T) {
	repaired, err := enableService("renet-no-such-service")
	if repaired || !errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
		t.Fatalf("enableService(missing) = %v, %v; want false, ERROR_SERVICE_DOES_NOT_EXIST", repaired, err)
	}
}
