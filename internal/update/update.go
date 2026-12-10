// Package update asks GitHub for the newest release, so the tray menu can point at a newer version.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Repo is where releases are read from.
const Repo = "syrrnight/renet"

// ReleasesURL is the page for release notes and manual downloads.
const ReleasesURL = "https://github.com/" + Repo + "/releases/latest"

// AssetLimit bounds downloads even if a release is malformed.
const AssetLimit = 512 << 20

var (
	client         = &http.Client{Timeout: 8 * time.Second}
	downloadClient = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || req.URL.Scheme != "https" || !releaseHost(req.URL.Hostname()) {
			return fmt.Errorf("github: unsafe release download redirect")
		}
		return nil
	}}
	apiBase = "https://api.github.com" // tests point this at a local server
)

// Release is the latest published GitHub release and the files attached to it.
type Release struct {
	TagName string  `json:"tag_name"`
	Assets  []Asset `json:"assets"`
}

// Asset is a release download and GitHub's SHA-256 digest for it.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
	Hash string `json:"digest"`
}

// Latest returns the tag of the newest release, e.g. "v0.3.4". GitHub leaves out prereleases.
func Latest(ctx context.Context) (string, error) {
	rel, err := LatestRelease(ctx)
	if err != nil {
		return "", err
	}
	return rel.TagName, nil
}

// LatestRelease reads the latest stable release and its downloadable assets.
func LatestRelease(ctx context.Context) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiBase+"/repos/"+Repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "reNet")
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("github: %s", resp.Status)
	}
	var rel Release
	// A release carries its notes, so the reply can be tens of kB; the limit only guards against a
	// wrong server answering.
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return Release{}, err
	}
	if !IsVersion(rel.TagName) {
		return Release{}, fmt.Errorf("github: invalid release tag %q", rel.TagName)
	}
	return rel, nil
}

// AssetFor selects the one release file intended for this operating system and CPU.
func AssetFor(rel Release, goos, arch string) (Asset, error) {
	want := ""
	switch goos {
	case "windows":
		if arch == "amd64" {
			want = "renet-setup.exe"
		}
	case "linux":
		if arch == "amd64" || arch == "arm64" {
			want = "renet-linux-universal.tar.gz"
		}
	case "darwin":
		switch arch {
		case "amd64":
			want = "renet-macos-intel.pkg"
		case "arm64":
			want = "renet-macos-apple-silicon.pkg"
		}
	}
	if want == "" {
		return Asset{}, fmt.Errorf("updates are not available for %s/%s", goos, arch)
	}
	for _, asset := range rel.Assets {
		if asset.Name == want {
			if asset.Size <= 0 || asset.Size > AssetLimit {
				return Asset{}, fmt.Errorf("github: invalid size for %s", want)
			}
			if _, err := parseDigest(asset.Hash); err != nil {
				return Asset{}, fmt.Errorf("github: %s has no valid SHA-256 digest", want)
			}
			u, err := url.Parse(asset.URL)
			if err != nil || u.Scheme != "https" || !releaseHost(u.Hostname()) {
				return Asset{}, fmt.Errorf("github: %s has an unsafe download URL", want)
			}
			return asset, nil
		}
	}
	return Asset{}, fmt.Errorf("github: release %s has no %s asset", rel.TagName, want)
}

// Download fetches and verifies an asset before returning its private temporary file.
func Download(ctx context.Context, asset Asset, progress func(done, total int64)) (string, func(), error) {
	if asset.Size <= 0 || asset.Size > AssetLimit {
		return "", nil, fmt.Errorf("github: invalid asset size")
	}
	expected, err := parseDigest(asset.Hash)
	if err != nil {
		return "", nil, err
	}
	u, err := url.Parse(asset.URL)
	if err != nil || u.Scheme != "https" || !releaseHost(u.Hostname()) {
		return "", nil, fmt.Errorf("github: unsafe release download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("User-Agent", "reNet")
	resp, err := downloadClient.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("github download: %s", resp.Status)
	}
	if resp.ContentLength > AssetLimit || resp.ContentLength > 0 && resp.ContentLength != asset.Size {
		return "", nil, fmt.Errorf("github: release asset size changed")
	}

	file, err := os.CreateTemp("", "renet-update-*"+filepath.Ext(asset.Name))
	if err != nil {
		return "", nil, err
	}
	path := filepath.Clean(file.Name())
	cleanup := func() { _ = os.Remove(path) }
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		cleanup()
		return "", nil, err
	}
	h := sha256.New()
	reader := &progressReader{r: io.LimitReader(resp.Body, asset.Size+1), h: h, progress: progress, total: asset.Size}
	n, copyErr := io.Copy(file, reader)
	if copyErr == nil && n != asset.Size {
		copyErr = fmt.Errorf("github: downloaded size %d does not match expected %d", n, asset.Size)
	}
	if copyErr == nil && !equalDigest(h, expected) {
		copyErr = fmt.Errorf("github: SHA-256 digest does not match")
	}
	if copyErr == nil {
		copyErr = file.Sync()
	}
	if closeErr := file.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		cleanup()
		return "", nil, copyErr
	}
	return path, cleanup, nil
}

type progressReader struct {
	r        io.Reader
	h        hash.Hash
	progress func(done, total int64)
	total    int64
	done     int64
}

func (r *progressReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		_, _ = r.h.Write(p[:n])
		r.done += int64(n)
		if r.progress != nil {
			r.progress(r.done, r.total)
		}
	}
	return n, err
}

func parseDigest(digest string) ([]byte, error) {
	value, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || len(value) != sha256.Size*2 {
		return nil, fmt.Errorf("github: invalid SHA-256 digest")
	}
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("github: invalid SHA-256 digest")
	}
	return decoded, nil
}

func equalDigest(h hash.Hash, expected []byte) bool {
	return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), hex.EncodeToString(expected))
}

func releaseHost(host string) bool {
	host = strings.ToLower(host)
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

// IsVersion reports whether v starts with a version number ("0.3.3", "0.3.3-dev", "v1.2").
// A build from source says "dev", which is not one.
func IsVersion(v string) bool {
	_, ok := numbers(v)
	return ok
}

// Newer reports whether release tag latest is newer than current. Anything after the number is
// ignored, so a dev build of 0.3.3 still hears about 0.3.4.
func Newer(current, latest string) bool {
	c, ok := numbers(current)
	if !ok {
		return false
	}
	l, ok := numbers(latest)
	if !ok {
		return false
	}
	for i := range c {
		if c[i] != l[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// numbers reads the leading dotted numbers, up to three: "v0.3.3-dev+1" -> 0.3.3.
func numbers(v string) ([3]int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	var out [3]int
	n := 0
	for n < len(out) {
		i := 0
		for i < len(v) && v[i] >= '0' && v[i] <= '9' {
			i++
		}
		if i == 0 {
			break
		}
		x, err := strconv.Atoi(v[:i])
		if err != nil {
			return out, false
		}
		out[n] = x
		n++
		v = strings.TrimPrefix(v[i:], ".")
	}
	return out, n > 0
}
