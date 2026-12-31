// Package update replaces the running nixora executable with a published
// GitHub release.
package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// RepoURL is the public repository that releases are published to.
const RepoURL = "https://github.com/nixora-hq/nixora-cli"

// maxDownload bounds both the archive and the executable inside it.
const maxDownload = 200 << 20

var versionPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?$`)

var client = &http.Client{
	Timeout: 10 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("refusing a redirect that is not HTTPS")
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	},
}

// Latest returns the version of the latest published release, without the
// leading "v". It follows the public "latest" link rather than the GitHub API,
// which limits how often unauthenticated clients can ask.
func Latest(ctx context.Context) (string, error) {
	resp, err := request(ctx, http.MethodHead, RepoURL+"/releases/latest")
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	tag := path.Base(resp.Request.URL.Path)
	if !versionPattern.MatchString(tag) {
		return "", errors.New("couldn't find a published release; see " + RepoURL + "/releases")
	}
	return strings.TrimPrefix(tag, "v"), nil
}

// Newer reports whether version a is newer than version b.
func Newer(a, b string) (bool, error) {
	pa, pb := versionPattern.FindStringSubmatch(a), versionPattern.FindStringSubmatch(b)
	if pa == nil || pb == nil {
		return false, fmt.Errorf("can't compare versions %q and %q", a, b)
	}
	for i := 1; i <= 3; i++ {
		na, _ := strconv.Atoi(pa[i])
		nb, _ := strconv.Atoi(pb[i])
		if na != nb {
			return na > nb, nil
		}
	}
	// A full release is newer than a pre-release of the same version.
	return pa[4] == "" && pb[4] != "", nil
}

// Install downloads the given release for this platform, verifies its
// checksum and replaces the running executable. It returns the path replaced.
// The current executable is left untouched if any step fails.
func Install(ctx context.Context, version string) (string, error) {
	exe, err := executable()
	if err != nil {
		return "", err
	}
	// Stage next to the executable so the final rename stays on one volume,
	// and so a missing write permission is found before downloading.
	staged, err := os.CreateTemp(filepath.Dir(exe), ".nixora-update-*")
	if err != nil {
		return "", writeError(exe, err)
	}
	defer os.Remove(staged.Name())
	defer staged.Close()

	name := archiveName(version)
	base := RepoURL + "/releases/download/v" + version + "/"
	sums, err := download(ctx, base+"checksums.txt")
	if err != nil {
		return "", err
	}
	archive, err := download(ctx, base+name)
	if err != nil {
		return "", err
	}
	if err := verify(archive, name, sums); err != nil {
		return "", err
	}
	binary, err := extract(archive)
	if err != nil {
		return "", err
	}
	if _, err := staged.Write(binary); err != nil {
		return "", writeError(exe, err)
	}
	if err := staged.Close(); err != nil {
		return "", writeError(exe, err)
	}
	if err := os.Chmod(staged.Name(), 0755); err != nil {
		return "", writeError(exe, err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := replace(exe, staged.Name()); err != nil {
		return "", writeError(exe, err)
	}
	return exe, nil
}

// CleanUp removes the previous executable left by an update on Windows, where
// a running program can be renamed but not deleted.
func CleanUp() {
	if runtime.GOOS != "windows" {
		return
	}
	if exe, err := executable(); err == nil {
		_ = os.Remove(oldPath(exe))
	}
}

func executable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

func oldPath(exe string) string { return exe + ".old" }

func replace(exe, staged string) error {
	if runtime.GOOS != "windows" {
		return os.Rename(staged, exe)
	}
	old := oldPath(exe)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(staged, exe); err != nil {
		if undo := os.Rename(old, exe); undo != nil {
			return fmt.Errorf("%w; the previous version is at %s", err, old)
		}
		return err
	}
	return nil
}

func writeError(exe string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("can't replace %s: permission denied. Close other running nixora commands, or run the update from an account that can write to that folder", exe)
	}
	return fmt.Errorf("can't replace %s: %w", exe, err)
}

func archiveName(version string) string {
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return "nixora_" + version + "_" + runtime.GOOS + "_" + runtime.GOARCH + ext
}

func request(ctx context.Context, method, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "nixora-cli")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach GitHub Releases: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub returned %s for %s", resp.Status, url)
	}
	return resp, nil
}

func download(ctx context.Context, url string) ([]byte, error) {
	resp, err := request(ctx, http.MethodGet, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return readLimited(resp.Body)
}

func readLimited(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("download failed: %w", err)
	}
	if len(b) > maxDownload {
		return nil, errors.New("the release is larger than expected")
	}
	return b, nil
}

func verify(archive []byte, name string, sums []byte) error {
	for _, line := range strings.Split(string(sums), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != name {
			continue
		}
		got := sha256.Sum256(archive)
		if !strings.EqualFold(fields[0], hex.EncodeToString(got[:])) {
			return errors.New("checksum mismatch for " + name + "; the update was not installed")
		}
		return nil
	}
	return errors.New("no checksum is published for " + name + "; the update was not installed")
}

// extract returns the nixora executable from this platform's archive format.
func extract(archive []byte) ([]byte, error) {
	if runtime.GOOS == "windows" {
		return extractZip(archive, "nixora.exe")
	}
	return extractTarGz(archive, "nixora")
}

func extractZip(archive []byte, name string) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range r.File {
		if f.Name != name {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return readLimited(rc)
	}
	return nil, errors.New("the release archive has no " + name)
}

func extractTarGz(archive []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	for r := tar.NewReader(gz); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the release archive has no " + name)
		}
		if err != nil {
			return nil, err
		}
		if h.Name == name && h.Typeflag == tar.TypeReg {
			return readLimited(r)
		}
	}
}
