package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionsAndChannels(t *testing.T) {
	for _, v := range [][2]string{{"0.2.9", "0.2.10"}, {"1.0.0-rc.2", "1.0.0-rc.11"}, {"1.0.0-1", "1.0.0-alpha"}, {"1.0.0-beta", "1.0.0"}, {"1.0.0-alpha", "1.0.0-alpha.1"}} {
		if n, e := Compare(v[0], v[1]); e != nil || n != -1 {
			t.Fatal(v, n, e)
		}
	}
	if _, e := Compare("1.0.0-rc.01", "1.0.0"); e == nil {
		t.Fatal("invalid numeric suffix")
	}
	if n, e := Compare("v1.2.3+a", "1.2.3+b"); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	row := func(tag string, pre bool) githubRelease {
		p := Pack(tag, "linux", "arm64")
		base := Repo + "/releases/download/" + tag + "/"
		return githubRelease{Tag: tag, Prerelease: pre, Assets: []asset{{p, base + p, 7000}, {"SHA256SUMS", base + "SHA256SUMS", 200}}}
	}
	rows := []githubRelease{row("v0.2.2", false), row("v0.3.0-rc.2", true), row("v0.2.9", false)}
	if s := selectRelease(rows, "0.2.1", "linux", "arm64", false, ""); s == nil || s.Version != "v0.2.9" {
		t.Fatal(s)
	}
	if s := selectRelease(rows, "0.2.1", "linux", "arm64", true, ""); s == nil || s.Version != "v0.3.0-rc.2" {
		t.Fatal(s)
	}
	if s := selectRelease(rows, "0.2.1", "linux", "amd64", false, "0.2.9"); s == nil || s.Version != "v0.2.2" {
		t.Fatal(s)
	}
	if Pack("v0.2.1", "windows", "amd64") != "Digital-Familiar-0.2.1-Windows-x64.zip" || Pack("v0.2.1", "android", "arm64") != "Digital-Familiar-0.2.1-Android-arm64.apk" || Pack("v0.2.1", "windows", "arm64") != "" {
		t.Fatal("platform selection")
	}
}

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }
func TestVerifiedStagingAndInterruptedDownload(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip()
	}
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for _, n := range []string{"familiar-linux-amd64", "familiar-linux-arm64", "Familiar.exe", "familiar-cli.exe"} {
		f, _ := z.Create(n)
		_, _ = f.Write(bytes.Repeat([]byte{1}, 6000))
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	r := Release{Package: Pack("v0.3.0", runtime.GOOS, runtime.GOARCH), Size: int64(data.Len()), Asset: Repo + "/fixture.zip", Sums: Repo + "/sum"}
	sha := sha256.Sum256(data.Bytes())
	for _, mode := range []string{"checksum", "interrupt", "success"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			c := client{&http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") != "" {
					t.Fatal("credential sent")
				}
				var b []byte
				var size int64
				if req.URL.String() == r.Sums {
					check := hex.EncodeToString(sha[:])
					if mode == "checksum" {
						check = strings.Repeat("a", 64)
					}
					b = []byte(fmt.Sprintf("%s  %s\n", check, r.Package))
					size = int64(len(b))
				} else {
					b = data.Bytes()
					size = int64(len(b))
					if mode == "interrupt" {
						b = b[:len(b)/2]
					}
				}
				return &http.Response{StatusCode: 200, ContentLength: size, Body: io.NopCloser(bytes.NewReader(b))}, nil
			})}}
			path, e := c.fetch(context.Background(), r, dir)
			if mode == "success" {
				if e != nil || filepath.Dir(path) != dir {
					t.Fatal(path, e)
				}
			} else if e == nil {
				t.Fatal("invalid package staged")
			}
			files, _ := os.ReadDir(dir)
			if mode != "success" && len(files) != 0 {
				t.Fatal("incomplete staging survived")
			}
		})
	}
}
