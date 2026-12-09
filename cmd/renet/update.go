package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/syrrnight/reNet/internal/platform"
	"github.com/syrrnight/reNet/internal/update"
)

// cmdUpdate is the privileged Linux helper launched by policykit. It accepts only the tag that is
// still latest, fetches the release from GitHub itself, verifies its published digest, and installs
// the matching binary from the universal archive.
func cmdUpdate(args []string) {
	if runtime.GOOS != "linux" || len(args) != 2 || args[0] != "apply" || !update.IsVersion(args[1]) {
		die(fmt.Errorf("usage: renet update apply v1.0.1 (Linux updater helper)"))
	}
	if os.Geteuid() != 0 {
		die(fmt.Errorf("the update helper needs administrator rights"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	rel, err := update.LatestRelease(ctx)
	if err != nil {
		die(err)
	}
	if rel.TagName != args[1] {
		die(fmt.Errorf("the latest release changed to %s; check for updates again", rel.TagName))
	}
	asset, err := update.AssetFor(rel, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		die(err)
	}
	path, cleanup, err := update.Download(ctx, asset, nil)
	if err != nil {
		die(err)
	}
	defer cleanup()
	if err := platform.InstallUpdate(path, false); err != nil {
		die(err)
	}
	fmt.Printf("Installed reNet %s.\n", rel.TagName)
}
