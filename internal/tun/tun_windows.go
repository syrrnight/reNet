package tun

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	wun "golang.zx2c4.com/wireguard/tun"

	"github.com/syrrnight/reNet/internal/logx"
	"github.com/syrrnight/reNet/internal/nics"
)

// Both callers already run elevated and have checked wintun.dll (platform.CheckDriver), so a failure
// here is Windows failing to set up the adapter (#99, #108).
const openHint = "Windows could not create the virtual adapter, see Troubleshooting at github.com/syrrnight/reNet"

// routes4 as `route` wants them: destination and mask.
var routes4win = [][2]string{{"0.0.0.0", "128.0.0.0"}, {"128.0.0.0", "128.0.0.0"}}

func init() {
	staleHook = restoreStrongHost
	prepareHook = ensureNetSetup
	wun.WintunTunnelType = "renet"
	// A fixed GUID keeps one Windows network profile instead of a new "Unidentified network" per run.
	if g, err := windows.GUIDFromString("{3f0d5a7e-9b1c-4e52-8a47-1c6b2d9e5f30}"); err == nil {
		wun.WintunStaticRequestedGUID = &g
	}
}

// configure gives the new adapter its addresses, MTU and routes, and returns its index.
func configure(name string, mtu int, ip4 netip.Prefix) (int, error) {
	ifc, err := waitIface(name, 5*time.Second)
	if err != nil {
		return 0, err
	}
	idx := strconv.Itoa(ifc.Index)
	addr, mask := ip4.Addr().String(), net.IP(net.CIDRMask(ip4.Bits(), 32)).String()
	// By index: netsh can know the adapter a moment before it knows its name.
	setAddr := func() error {
		return run("netsh", "interface", "ipv4", "set", "address", "name="+idx, "source=static",
			"address="+addr, "mask="+mask, "store=active")
	}
	err = setAddr()
	// Windows now and then refuses or drops an address set the moment the adapter appears, and
	// without it nothing routed into the adapter can be sent (all traffic dies), so make sure it stuck.
	for try := 1; !hasAddr(ifc, addr); try++ {
		if try > 20 {
			if err == nil {
				err = fmt.Errorf("adapter %q did not keep its address %s", name, addr)
			}
			return ifc.Index, err
		}
		if try%4 == 0 {
			err = setAddr()
		}
		time.Sleep(250 * time.Millisecond)
	}
	// Before the capture routes: our pinned sockets must keep working the moment they exist.
	if err := startStrongHost(ifc.Index); err != nil {
		return ifc.Index, fmt.Errorf("protect Windows network settings: %w", err)
	}
	// Windows gives Wintun adapters an MTU of 65535. Match the stack's MTU, so Windows sizes TCP
	// segments to it and fragments bigger UDP datagrams instead of sending packets the stack drops.
	mtuArg := "mtu=" + strconv.Itoa(mtu)
	if e := run("netsh", "interface", "ipv4", "set", "subinterface", "interface="+idx, mtuArg, "store=active"); e != nil {
		logx.Printf("warning: could not set IPv4 MTU: %v\n", e)
	}
	for _, dst := range routes4win {
		if err = run("route", "add", dst[0], "mask", dst[1], "0.0.0.0", "metric", "1", "if", idx); err != nil {
			return ifc.Index, err
		}
	}
	// IPv6 is best-effort: if it can't be set up, IPv4 still works and IPv6 stays on its normal path.
	if e := run("netsh", "interface", "ipv6", "add", "address", "interface="+idx, "address="+tunIP6+"/64", "store=active"); e != nil {
		logx.Printf("warning: IPv6 not captured: %v\n", e)
	} else {
		if e := run("netsh", "interface", "ipv6", "set", "subinterface", "interface="+idx, mtuArg, "store=active"); e != nil {
			logx.Printf("warning: could not set IPv6 MTU: %v\n", e)
		}
		for _, p := range routes6 {
			if e := run("netsh", "interface", "ipv6", "add", "route", "prefix="+p, "interface="+idx, "metric=1", "store=active"); e != nil {
				logx.Printf("warning: IPv6 route %s: %v\n", p, e)
			}
		}
	}
	return ifc.Index, nil
}

func delRoutes(idx int) {
	defer stopStrongHost()
	for _, dst := range routes4win {
		run("route", "delete", dst[0], "mask", dst[1], "0.0.0.0", "if", strconv.Itoa(idx))
	}
	for _, p := range routes6 {
		run("netsh", "interface", "ipv6", "delete", "route", "prefix="+p, "interface="+strconv.Itoa(idx), "store=active")
	}
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return cmdError(name, args, err, out)
	}
	return nil
}

func waitIface(name string, d time.Duration) (*net.Interface, error) {
	deadline := time.Now().Add(d)
	for {
		ifc, err := net.InterfaceByName(name)
		if err == nil {
			return ifc, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("adapter %q did not appear: %w", name, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func hasAddr(ifc *net.Interface, ip string) bool {
	addrs, _ := ifc.Addrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.String() == ip {
			return true
		}
	}
	return false
}

// On an adapter with weak host send or forwarding turned on (Mobile Hotspot, Internet Connection
// Sharing, Hyper-V and some VPNs do that), Windows ignores a socket's bound address and
// IP_UNICAST_IF and routes by destination only, so once the capture routes exist our own pinned
// flows go back into the TUN: every adapter shows "no internet" and all traffic stops. While
// capture is on, both are turned off on the adapters we use, and put back on off, or on the next
// start after a crash (the file below remembers them).
var strongHost struct {
	mu      sync.Mutex
	checked map[int]bool
	restore []string // "family index weakhostsend=X forwarding=Y", to put back
	stop    chan struct{}
}

const strongHostRegistryPath = `SOFTWARE\Night\reNet\Recovery`

func startStrongHost(tunIdx int) error {
	if err := saveStrongHost(nil); err != nil {
		return err
	}
	stop := make(chan struct{})
	strongHost.mu.Lock()
	strongHost.checked, strongHost.restore, strongHost.stop = map[int]bool{tunIdx: true}, nil, stop
	strongHost.mu.Unlock()
	if err := syncStrongHost(stop); err != nil {
		stopStrongHost()
		return err
	}
	go func() {
		t := time.NewTicker(5 * time.Second) // a tether plugged in later
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if err := syncStrongHost(stop); err != nil {
					logx.Printf("warning: could not update Windows network settings: %v\n", err)
				}
			}
		}
	}()
	return nil
}

func syncStrongHost(stop chan struct{}) error {
	found, err := nics.DiscoverNics(nil, nil)
	if err != nil {
		return err
	}
	strongHost.mu.Lock()
	defer strongHost.mu.Unlock()
	if strongHost.stop != stop {
		return nil // capture was switched off meanwhile
	}
	var idx []string
	for _, n := range found {
		if !strongHost.checked[n.Index] {
			strongHost.checked[n.Index] = true
			idx = append(idx, strconv.Itoa(n.Index))
		}
	}
	if len(idx) == 0 {
		return nil
	}
	// Get-NetIPInterface prints enum names, which unlike netsh's output are not translated.
	// HideWindow: without it, every new adapter flashes a PowerShell console (#10).
	ps := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-NetIPInterface -InterfaceIndex "+strings.Join(idx, ",")+" -ErrorAction SilentlyContinue | "+
			"Where-Object { $_.WeakHostSend -eq 'Enabled' -or $_.Forwarding -eq 'Enabled' } | "+
			"ForEach-Object { '{0} {1} {2} {3}' -f $_.AddressFamily, $_.InterfaceIndex, $_.WeakHostSend, $_.Forwarding }")
	ps.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := ps.Output()
	if err != nil {
		return fmt.Errorf("check adapter settings: %w", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Fields(line) // IPv4 14 Enabled Disabled
		if len(f) != 4 {
			continue
		}
		fam := strings.ToLower(f[0])
		if fam != "ipv4" && fam != "ipv6" {
			continue
		}
		if !validIfIndex(f[1]) || !validEnabledState(f[2]) || !validEnabledState(f[3]) {
			continue
		}
		restore := fmt.Sprintf("%s %s weakhostsend=%s forwarding=%s", fam, f[1], strings.ToLower(f[2]), strings.ToLower(f[3]))
		next := append(append([]string(nil), strongHost.restore...), restore)
		if err := saveStrongHost(next); err != nil {
			return fmt.Errorf("save recovery settings: %w", err)
		}
		strongHost.restore = next
		if err := run("netsh", "interface", fam, "set", "interface", "interface="+f[1],
			"weakhostsend=disabled", "forwarding=disabled", "store=active"); err != nil {
			logx.Printf("warning: %v\n", err)
			continue
		}
		logx.Printf("note: turned off weak host send and forwarding on adapter %s (%s) while merging; "+
			"Windows ignores pinned connections there. Sharing its connection (Mobile Hotspot) pauses until renet is off.\n", f[1], f[0])
	}
	return nil
}

func stopStrongHost() {
	strongHost.mu.Lock()
	defer strongHost.mu.Unlock()
	if strongHost.stop != nil {
		close(strongHost.stop)
		strongHost.stop = nil
	}
	if err := putBack(strongHost.restore); err != nil {
		logx.Printf("warning: could not restore Windows network settings: %v\n", err)
		return
	}
	strongHost.restore = nil
	if err := clearStrongHost(); err != nil {
		logx.Printf("warning: could not clear Windows recovery settings: %v\n", err)
	}
}

// restoreStrongHost restores state left in the administrator-only registry key after a crash.
func restoreStrongHost() {
	lines, err := readStrongHost()
	if err != nil {
		if !errors.Is(err, registry.ErrNotExist) {
			logx.Printf("warning: could not read Windows recovery settings: %v\n", err)
		}
		return
	}
	if err := putBack(lines); err != nil {
		logx.Printf("warning: could not restore Windows network settings: %v\n", err)
		return
	}
	if err := clearStrongHost(); err != nil {
		logx.Printf("warning: could not clear Windows recovery settings: %v\n", err)
	}
}

func putBack(lines []string) error {
	var lastErr error
	for _, l := range lines {
		family, index, weakHost, forwarding, ok := parseStrongHostRestore(l)
		if !ok {
			lastErr = fmt.Errorf("invalid Windows network recovery entry")
			continue
		}
		if err := run("netsh", "interface", family, "set", "interface", "interface="+index, weakHost, forwarding, "store=active"); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

func parseStrongHostRestore(line string) (family, index, weakHost, forwarding string, ok bool) {
	f := strings.Fields(line)
	if len(f) != 4 || (f[0] != "ipv4" && f[0] != "ipv6") || !validIfIndex(f[1]) ||
		!validSetting(f[2], "weakhostsend") || !validSetting(f[3], "forwarding") {
		return "", "", "", "", false
	}
	return f[0], f[1], strings.ToLower(f[2]), strings.ToLower(f[3]), true
}

func validIfIndex(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0
}

func validEnabledState(s string) bool {
	return strings.EqualFold(s, "enabled") || strings.EqualFold(s, "disabled")
}

func validSetting(s, name string) bool {
	prefix := name + "="
	if !strings.HasPrefix(strings.ToLower(s), prefix) {
		return false
	}
	return validEnabledState(strings.TrimPrefix(strings.ToLower(s), prefix))
}

func saveStrongHost(lines []string) error {
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, strongHostRegistryPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue("Restore", strings.Join(lines, "\n"))
}

func readStrongHost() ([]string, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, strongHostRegistryPath, registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer key.Close()
	text, _, err := key.GetStringValue("Restore")
	if err != nil {
		return nil, err
	}
	if text == "" {
		return nil, nil
	}
	return strings.Split(text, "\n"), nil
}

func clearStrongHost() error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, strongHostRegistryPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer key.Close()
	err = key.DeleteValue("Restore")
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}
