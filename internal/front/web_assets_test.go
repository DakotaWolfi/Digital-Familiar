package front

import (
	"bytes"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestDashboardScriptsAreServed(t *testing.T) {
	src := regexp.MustCompile(`(?i)<script\b[^>]*\bsrc\s*=\s*["']([^"']+)["']`)
	web := Web()
	for _, page := range []string{"/", "/habitat.html"} {
		t.Run(page, func(t *testing.T) {
			document := httptest.NewRequest(http.MethodGet, page, nil)
			html := httptest.NewRecorder()
			web.ServeHTTP(html, document)
			if html.Code != http.StatusOK {
				t.Fatalf("dashboard status %d", html.Code)
			}
			scripts := src.FindAllStringSubmatch(html.Body.String(), -1)
			if len(scripts) == 0 {
				t.Fatal("dashboard did not reference scripts")
			}
			for _, script := range scripts {
				t.Run(script[1], func(t *testing.T) {
					ref, err := url.Parse(script[1])
					if err != nil || ref.Scheme != "" || ref.Host != "" {
						t.Fatalf("expected a local script, got %q", script[1])
					}
					target := document.URL.ResolveReference(ref)
					response := httptest.NewRecorder()
					web.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target.RequestURI(), nil))
					if response.Code != http.StatusOK {
						t.Fatalf("script %s returned HTTP %d", target.Path, response.Code)
					}
					media, _, err := mime.ParseMediaType(response.Header().Get("Content-Type"))
					if err != nil || (media != "text/javascript" && media != "application/javascript") {
						t.Fatalf("script has unexpected Content-Type %q", media)
					}
					file, err := assets.ReadFile("assets/" + strings.TrimPrefix(target.Path, "/"))
					if err != nil || len(file) == 0 || !bytes.Equal(response.Body.Bytes(), file) {
						t.Fatalf("route did not serve the embedded script: %v", err)
					}
				})
			}
		})
	}
}
