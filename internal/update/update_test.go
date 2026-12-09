package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		current, latest string
		want            bool
	}{
		{"0.3.3", "v0.3.4", true},
		{"v0.3.3", "v0.3.4", true},
		{"0.3.3", "v0.3.3", false},
		{"0.3.4", "v0.3.3", false},
		{"0.3.10", "v0.3.9", false}, // numbers, not text
		{"0.9.9", "v0.10.0", true},
		{"0.3", "v0.3.0", false}, // missing numbers count as zero
		{"0.3.3-dev+abc", "v0.3.4", true},
		{"0.3.3", "v0.3.4-rc1", true}, // GitHub leaves prereleases out, but be able to read one
		{"dev", "v0.3.4", false},      // a build from source has nothing to compare
		{"0.3.3", "dev", false},
	} {
		if got := Newer(c.current, c.latest); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.current, c.latest, got, c.want)
		}
	}
}

func TestIsVersion(t *testing.T) {
	for v, want := range map[string]bool{
		"0.3.3":          true,
		"v1.2":           true,
		"0.3.3-dev+menu": true,
		"dev":            false,
		"":               false,
	} {
		if got := IsVersion(v); got != want {
			t.Errorf("IsVersion(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestLatestReadsTheTagAndIdentifiesItself(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/"+Repo+"/releases/latest" {
			t.Errorf("asked for %q", r.URL.Path)
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("GitHub wants a User-Agent")
		}
		io.WriteString(w, `{"tag_name":"v0.3.4"}`)
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()

	tag, err := Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if tag != "v0.3.4" {
		t.Fatalf("Latest = %q, want v0.3.4", tag)
	}
}

func TestLatestHandlesABigReleaseBody(t *testing.T) {
	// A release carries its notes: the reply can be far bigger than the tag we want.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"tag_name":"v0.3.4","body":"`)
		io.WriteString(w, strings.Repeat("x", 200<<10))
		io.WriteString(w, `"}`)
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()

	tag, err := Latest(context.Background())
	if err != nil {
		t.Fatalf("Latest with long release notes: %v", err)
	}
	if tag != "v0.3.4" {
		t.Fatalf("Latest = %q, want v0.3.4", tag)
	}
}

func TestLatestFailsLoudly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer srv.Close()
	old := apiBase
	apiBase = srv.URL
	defer func() { apiBase = old }()

	if _, err := Latest(context.Background()); err == nil {
		t.Fatal("a 403 must be an error, not an empty tag")
	}
}

func TestAssetForSelectsTheRequestedBuild(t *testing.T) {
	rel := Release{TagName: "v1.0.2", Assets: []Asset{
		{Name: "renet-setup.exe", URL: "https://github.com/" + Repo + "/releases/download/v1.0.2/renet-setup.exe", Size: 10, Hash: "sha256:" + strings.Repeat("a", 64)},
		{Name: "renet-linux-universal.tar.gz", URL: "https://github.com/" + Repo + "/releases/download/v1.0.2/renet-linux-universal.tar.gz", Size: 10, Hash: "sha256:" + strings.Repeat("a", 64)},
		{Name: "renet-macos-intel.pkg", URL: "https://github.com/" + Repo + "/releases/download/v1.0.2/renet-macos-intel.pkg", Size: 10, Hash: "sha256:" + strings.Repeat("a", 64)},
		{Name: "renet-macos-apple-silicon.pkg", URL: "https://github.com/" + Repo + "/releases/download/v1.0.2/renet-macos-apple-silicon.pkg", Size: 10, Hash: "sha256:" + strings.Repeat("a", 64)},
	}}
	for _, c := range []struct{ os, arch, want string }{
		{"windows", "amd64", "renet-setup.exe"},
		{"linux", "amd64", "renet-linux-universal.tar.gz"},
		{"linux", "arm64", "renet-linux-universal.tar.gz"},
		{"darwin", "amd64", "renet-macos-intel.pkg"},
		{"darwin", "arm64", "renet-macos-apple-silicon.pkg"},
	} {
		asset, err := AssetFor(rel, c.os, c.arch)
		if err != nil || asset.Name != c.want {
			t.Errorf("AssetFor(%s/%s) = %q, %v; want %q", c.os, c.arch, asset.Name, err, c.want)
		}
	}
	if _, err := AssetFor(rel, "linux", "riscv64"); err == nil {
		t.Fatal("an unsupported release architecture must not select a download")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownloadVerifiesDigestAndReportsProgress(t *testing.T) {
	body := []byte("installer bytes")
	digest := sha256.Sum256(body)
	oldClient := downloadClient
	downloadClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "github.com" {
			t.Errorf("download host = %q", r.URL.Host)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})}
	defer func() { downloadClient = oldClient }()

	asset := Asset{Name: "renet-setup.exe", URL: "https://github.com/" + Repo + "/renet-setup.exe", Size: int64(len(body)), Hash: "sha256:" + hex.EncodeToString(digest[:])}
	var last int64
	path, cleanup, err := Download(context.Background(), asset, func(done, _ int64) { last = done })
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	defer cleanup()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("downloaded bytes = %q, %v", got, err)
	}
	if last != int64(len(body)) {
		t.Fatalf("final progress = %d, want %d", last, len(body))
	}

	asset.Hash = "sha256:" + strings.Repeat("0", 64)
	if _, _, err := Download(context.Background(), asset, nil); err == nil {
		t.Fatal("a digest mismatch must fail")
	}
}

func TestAssetForRejectsUnsafeURLsAndMissingDigests(t *testing.T) {
	for _, asset := range []Asset{
		{Name: "renet-setup.exe", URL: "http://github.com/renet-setup.exe", Size: 10, Hash: "sha256:" + strings.Repeat("a", 64)},
		{Name: "renet-setup.exe", URL: "https://example.com/renet-setup.exe", Size: 10, Hash: "sha256:" + strings.Repeat("a", 64)},
		{Name: "renet-setup.exe", URL: "https://github.com/renet-setup.exe", Size: 10},
	} {
		if _, err := AssetFor(Release{TagName: "v1.0.2", Assets: []Asset{asset}}, "windows", "amd64"); err == nil {
			t.Errorf("unsafe or unsigned asset accepted: %+v", asset)
		}
	}
}
