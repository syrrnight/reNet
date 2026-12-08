package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/syrrnight/reNet/internal/engine"
	"github.com/syrrnight/reNet/internal/platform"
	"github.com/syrrnight/reNet/internal/state"
)

// cmdLimit lists saved caps, or sets one. A running instance applies the change through a marker
// file; otherwise limits.json is updated for the next start.
func cmdLimit(args []string) {
	fs := flag.NewFlagSet("limit", flag.ExitOnError)
	dir := fs.String("state-dir", state.DefaultDir(), "state directory")
	fs.Parse(args)
	rest := fs.Args()

	if len(rest) == 0 {
		limits, err := state.LoadLimits(*dir)
		if err != nil {
			die(err)
		}
		if len(limits) == 0 {
			fmt.Println("No speed limits set.")
			return
		}
		names := make([]string, 0, len(limits))
		for name := range limits {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Printf("%-14s %s\n", name, limitPhrase(limits[name]))
		}
		return
	}
	if len(rest) != 2 {
		fmt.Fprintln(os.Stderr, "usage: renet limit <adapter> <Mbit/s>   (0, off or unlimited removes the cap)")
		os.Exit(2)
	}
	name := strings.TrimSpace(rest[0])
	mbitPerSec, err := engine.ParseLimit(rest[1])
	if err != nil {
		die(err)
	}
	live, err := limitApply(*dir, name, mbitPerSec, platform.InstanceRunning(), limitWait)
	if err != nil {
		die(err)
	}
	if live {
		fmt.Printf("%s: %s.\n", name, limitPhrase(mbitPerSec))
	} else {
		fmt.Printf("%s: %s. It takes effect the next time renet starts.\n", name, limitPhrase(mbitPerSec))
	}
}

// limitWait is how long `renet limit` waits for a running instance to apply and save the cap.
var limitWait = 4 * time.Second

// limitApply saves a cap and reports whether a running instance applied it.
func limitApply(dir, name string, mbitPerSec float64, running bool, wait time.Duration) (live bool, err error) {
	if !running {
		limits, err := state.LoadLimits(dir)
		if err != nil {
			return false, err
		}
		if mbitPerSec <= 0 {
			delete(limits, name)
		} else {
			limits[name] = mbitPerSec
		}
		return false, state.SaveLimits(dir, limits)
	}
	if err := state.SendLimit(dir, state.LimitRequest{Adapter: name, Mbps: mbitPerSec}); err != nil {
		return true, err
	}
	// The instance applies it within a second and saves limits.json; wait for that as proof.
	deadline := time.Now().Add(wait)
	for {
		if limits, err := state.LoadLimits(dir); err == nil {
			got, set := limits[name]
			if (mbitPerSec <= 0 && !set) || (set && got == mbitPerSec) {
				return true, nil
			}
		}
		if time.Now().After(deadline) {
			return true, fmt.Errorf("sent the limit, but the running instance did not apply it")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func limitPhrase(mbitPerSec float64) string {
	if mbitPerSec <= 0 {
		return "unlimited"
	}
	return strconv.FormatFloat(mbitPerSec, 'f', -1, 64) + " Mbit/s"
}
