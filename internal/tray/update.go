package tray

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"fyne.io/systray"

	"github.com/syrrnight/reNet/internal/logx"
	"github.com/syrrnight/reNet/internal/platform"
	"github.com/syrrnight/reNet/internal/update"
)

const updateEvery = 6 * time.Hour

const (
	updateRetry = 2 * time.Minute
	updateMax   = 30 * time.Minute
)

// watchUpdates checks the latest release quietly at startup and every six hours.
func (u *trayUI) watchUpdates() {
	if !update.IsVersion(u.version) {
		return
	}
	retry := updateRetry
	for {
		wait := updateEvery
		if u.checkUpdates.Load() {
			rel, err := latestRelease()
			if err != nil {
				logx.Printf("update check: %v (next try in %s)\n", err, retry)
				wait, retry = retry, min(2*retry, updateMax)
			} else {
				retry = updateRetry
				if update.Newer(u.version, rel.TagName) {
					if _, err := update.AssetFor(rel, runtime.GOOS, runtime.GOARCH); err != nil {
						logx.Printf("update check: %v\n", err)
					} else {
						u.newRelease <- rel
					}
				}
			}
		}
		select {
		case <-u.recheck:
		case <-time.After(wait):
		}
	}
}

func (u *trayUI) setUpdateCheck(on bool) {
	u.checkUpdates.Store(on)
	if on {
		select {
		case u.recheck <- struct{}{}:
		default:
		}
		return
	}
	if u.updateBusy.Load() {
		return
	}
	u.availableRelease = nil
	u.versionItem.SetTitle(versionLabel(u.version))
	u.versionItem.SetTooltip(versionTip)
	setSymbol(u.versionItem, "info")
}

func latestRelease() (update.Release, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return update.LatestRelease(ctx)
}

const versionTip = "The version of reNet that is running. Click to check for updates; available updates install here."

func (u *trayUI) showUpdate(rel update.Release) {
	logx.Printf("update check: %s is available\n", rel.TagName)
	u.availableRelease = &rel
	u.versionItem.SetTitle("Install update " + rel.TagName)
	u.versionItem.SetTooltip("Download and install reNet " + rel.TagName + " without opening a browser.")
	setSymbol(u.versionItem, "download")
}

func (u *trayUI) startUpdate(rel update.Release) {
	if !u.updateBusy.CompareAndSwap(false, true) {
		return
	}
	u.updateTag = rel.TagName
	u.versionItem.SetTitle("Preparing reNet " + rel.TagName + "…")
	u.versionItem.SetTooltip("Downloading and verifying the update before installation.")
	go func() {
		var err error
		if platform.NeedsUpdateElevation() {
			u.sendUpdateProgress("Waiting for administrator approval…")
			err = platform.RequestUpdate(rel.TagName)
		} else {
			var path string
			var cleanup func()
			asset, assetErr := update.AssetFor(rel, runtime.GOOS, runtime.GOARCH)
			if assetErr != nil {
				err = assetErr
			} else {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
				defer cancel()
				path, cleanup, err = update.Download(ctx, asset, func(done, total int64) {
					if total > 0 {
						u.sendUpdateProgress(fmt.Sprintf("Downloading reNet %s… %d%%", rel.TagName, done*100/total))
					}
				})
				if cleanup != nil {
					defer cleanup()
				}
				if err == nil {
					u.sendUpdateProgress("Installing reNet " + rel.TagName + "…")
					err = platform.InstallUpdate(path, u.prefs.LookupISP)
				}
			}
		}
		if err == nil {
			err = platform.RestartAfterUpdate()
		}
		u.updateDone <- err
	}()
}

func (u *trayUI) sendUpdateProgress(text string) {
	select {
	case u.updateProgress <- text:
	default:
		select {
		case <-u.updateProgress:
		default:
		}
		select {
		case u.updateProgress <- text:
		default:
		}
	}
}

func (u *trayUI) finishUpdate(err error) {
	u.updateBusy.Store(false)
	if err == nil {
		systray.Quit()
		return
	}
	logx.Printf("update install: %v\n", err)
	tag := u.updateTag
	if tag == "" {
		tag = "available update"
	}
	u.versionItem.SetTitle("Retry update " + tag)
	u.versionItem.SetTooltip("The update failed: " + err.Error() + ". Click to retry.")
}
