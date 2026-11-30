package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const Repo = "https://github.com/DakotaWolfi/Digital-Familiar"
const api = "https://api.github.com/repos/DakotaWolfi/Digital-Familiar/releases"
const maxPackage = 120 << 20

// Digital Familiar maintenance releases may add a fourth numeric component.
var releaseVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\.(0|[1-9][0-9]*))?(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

func version(s string) []string {
	v := releaseVersion.FindStringSubmatch(strings.TrimPrefix(s, "v"))
	if v != nil && v[5] != "" {
		for _, p := range strings.Split(v[5], ".") {
			if len(p) > 1 && p[0] == '0' && numeric(p) {
				return nil
			}
		}
	}
	return v
}
func numeric(s string) bool { return strings.Trim(s, "0123456789") == "" }
func digits(a, b string) int {
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return strings.Compare(a, b)
}
func Compare(a, b string) (int, error) {
	x, y := version(a), version(b)
	if x == nil || y == nil {
		return 0, errors.New("invalid release version")
	}
	for i := 1; i <= 4; i++ {
		a, b := x[i], y[i]
		if a == "" {
			a = "0"
		}
		if b == "" {
			b = "0"
		}
		if n := digits(a, b); n != 0 {
			return n, nil
		}
	}
	if x[5] == y[5] {
		return 0, nil
	}
	if x[5] == "" {
		return 1, nil
	}
	if y[5] == "" {
		return -1, nil
	}
	xs, ys := strings.Split(x[5], "."), strings.Split(y[5], ".")
	for i := 0; i < min(len(xs), len(ys)); i++ {
		a, b := xs[i], ys[i]
		n := 0
		switch {
		case numeric(a) && numeric(b):
			n = digits(a, b)
		case numeric(a):
			n = -1
		case numeric(b):
			n = 1
		default:
			n = strings.Compare(a, b)
		}
		if n != 0 {
			return n, nil
		}
	}
	return digits(fmt.Sprint(len(xs)), fmt.Sprint(len(ys))), nil
}

type asset struct {
	Name string
	URL  string `json:"browser_download_url"`
	Size int64
}
type githubRelease struct {
	Tag               string `json:"tag_name"`
	Body              string
	Draft, Prerelease bool
	Assets            []asset
}
type Release struct {
	Version, Notes, Page, Package string
	Size                          int64
	Asset, Sums                   string `json:"-"`
}

func Pack(v, os, arch string) string {
	if version(v) == nil {
		return ""
	}
	base := "Digital-Familiar-" + strings.TrimPrefix(v, "v") + "-"
	switch {
	case os == "windows" && arch == "amd64":
		return base + "Windows-x64.zip"
	case os == "linux" && (arch == "amd64" || arch == "arm64"):
		return base + "Linux.zip"
	case os == "android" && arch == "arm64":
		return base + "Android-arm64.apk"
	}
	return ""
}
func selectRelease(rows []githubRelease, current, os, arch string, pre bool, skip string) *Release {
	var best *Release
	for _, r := range rows {
		n, e := Compare(r.Tag, current)
		sk, se := Compare(r.Tag, skip)
		if r.Draft || e != nil || n <= 0 || (se == nil && sk == 0) || (!pre && (r.Prerelease || version(r.Tag)[5] != "")) {
			continue
		}
		if best != nil {
			c, _ := Compare(r.Tag, best.Version)
			if c <= 0 {
				continue
			}
		}
		name := Pack(r.Tag, os, arch)
		if name == "" {
			continue
		}
		var a, sum asset
		for _, v := range r.Assets {
			switch v.Name {
			case name:
				a = v
			case "SHA256SUMS":
				sum = v
			}
		}
		prefix := Repo + "/releases/download/" + r.Tag + "/"
		if a.URL != prefix+name || sum.URL != prefix+"SHA256SUMS" || a.Size <= 0 || a.Size > maxPackage {
			continue
		}
		notes := r.Body
		if len(notes) > 32000 {
			notes = notes[:32000]
		}
		best = &Release{r.Tag, notes, Repo + "/releases/tag/" + r.Tag, a.Name, a.Size, a.URL, sum.URL}
	}
	return best
}
func trusted(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch u.Hostname() {
	case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		return true
	}
	return false
}

type client struct{ http *http.Client }

func github() client {
	return client{&http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(r *http.Request, chain []*http.Request) error {
		if len(chain) > 5 || !trusted(r.URL) {
			return errors.New("unexpected release redirect")
		}
		return nil
	}}}
}
func (c client) get(ctx context.Context, address string, limit int64, out io.Writer) error {
	u, e := url.Parse(address)
	if e != nil || !trusted(u) {
		return errors.New("unexpected release source")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "Digital-Familiar-Update")
	res, e := c.http.Do(req)
	if e != nil {
		return errors.New("GitHub connection unavailable or download interrupted")
	}
	defer res.Body.Close()
	if res.StatusCode == 403 || res.StatusCode == 429 {
		return errors.New("GitHub rate limit or access restriction; try again later")
	}
	if res.StatusCode != 200 {
		return fmt.Errorf("GitHub returned HTTP %d", res.StatusCode)
	}
	n, e := io.Copy(out, io.LimitReader(res.Body, limit+1))
	if e != nil || (res.ContentLength >= 0 && n != res.ContentLength) {
		return errors.New("release download interrupted")
	}
	if n > limit {
		return errors.New("release download exceeds allowed size")
	}
	return nil
}
func (c client) check(ctx context.Context, current string, p Preferences) (*Release, error) {
	var all []githubRelease
	for page := 1; page <= 3; page++ {
		var b strings.Builder
		if e := c.get(ctx, fmt.Sprintf("%s?per_page=30&page=%d", api, page), 4<<20, &b); e != nil {
			return nil, e
		}
		var rows []githubRelease
		if e := json.Unmarshal([]byte(b.String()), &rows); e != nil || rows == nil {
			return nil, errors.New("GitHub sent malformed release data")
		}
		all = append(all, rows...)
		if len(rows) < 30 {
			break
		}
	}
	return selectRelease(all, current, runtime.GOOS, runtime.GOARCH, p.Prereleases, p.Skipped), nil
}
func checksum(manifest, name string) (string, error) {
	found := ""
	for _, line := range strings.Split(manifest, "\n") {
		parts := strings.Fields(line)
		if len(parts) != 2 || parts[1] != name {
			continue
		}
		v, e := hex.DecodeString(parts[0])
		if found != "" || e != nil || len(v) != sha256.Size {
			return "", errors.New("invalid or duplicate package checksum")
		}
		found = strings.ToLower(parts[0])
	}
	if found == "" {
		return "", errors.New("package missing from SHA256SUMS")
	}
	return found, nil
}
func FileSHA(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, maxPackage+1))
	if n > maxPackage {
		return "", errors.New("file exceeds package budget")
	}
	return hex.EncodeToString(h.Sum(nil)), e
}
func (c client) fetch(ctx context.Context, r Release, dir string) (string, error) {
	var sums strings.Builder
	if e := c.get(ctx, r.Sums, 64<<10, &sums); e != nil {
		return "", e
	}
	sha, e := checksum(sums.String(), r.Package)
	if e != nil {
		return "", e
	}
	place, e := os.MkdirTemp(dir, "fetch-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(place)
	pkg := filepath.Join(place, r.Package)
	f, e := os.OpenFile(pkg, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	e = c.get(ctx, r.Asset, r.Size, f)
	ce := f.Close()
	if e != nil {
		return "", e
	}
	if ce != nil {
		return "", ce
	}
	size, e := os.Stat(pkg)
	if e != nil || size.Size() != r.Size {
		return "", errors.New("release package size mismatch")
	}
	actual, e := FileSHA(pkg)
	if e != nil || actual != sha {
		return "", errors.New("SHA-256 mismatch; package rejected")
	}
	if strings.HasSuffix(pkg, ".apk") {
		z, e := zip.OpenReader(pkg)
		if e != nil {
			return "", errors.New("invalid APK")
		}
		names := map[string]bool{}
		for _, f := range z.File {
			names[f.Name] = true
		}
		z.Close()
		if !names["AndroidManifest.xml"] || !names["lib/arm64-v8a/libfamiliar.so"] {
			return "", errors.New("unexpected Android package layout")
		}
		target := filepath.Join(dir, "ready.apk")
		if e = os.Rename(pkg, target); e != nil {
			return "", e
		}
		return target, nil
	}
	target, e := os.MkdirTemp(dir, "version-")
	if e != nil {
		return "", e
	}
	if e = unpack(pkg, target, runtime.GOOS, runtime.GOARCH); e != nil {
		os.RemoveAll(target)
		return "", e
	}
	return target, nil
}
func unpack(path, dest, osName, arch string) error {
	z, e := zip.OpenReader(path)
	if e != nil {
		return e
	}
	defer z.Close()
	expected := []string{"familiar-linux-" + arch}
	if osName == "windows" {
		expected = []string{"Familiar.exe", "familiar-cli.exe"}
	}
	selected := map[string]*zip.File{}
	for _, f := range z.File {
		name := f.Name
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(name)))
		if clean != name || strings.ContainsAny(name, "\\:") || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "../") || f.Mode()&os.ModeSymlink != 0 {
			return errors.New("unexpected archive path")
		}
		if name == "Familiar.exe" || name == "familiar-cli.exe" || name == "familiar-linux-"+arch {
			if selected[name] != nil || f.UncompressedSize64 < 4096 || f.UncompressedSize64 > maxPackage {
				return errors.New("invalid executable in release archive")
			}
			selected[name] = f
		}
	}
	for _, n := range expected {
		f := selected[n]
		if f == nil {
			return errors.New("platform executable is absent from package")
		}
		source, e := f.Open()
		if e != nil {
			return e
		}
		target, e := os.OpenFile(filepath.Join(dest, n), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			source.Close()
			return e
		}
		_, e = io.Copy(target, source)
		closing := target.Close()
		source.Close()
		if e != nil {
			return e
		}
		if closing != nil {
			return closing
		}
	}
	return nil
}
