package front

import (
	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/familiar"
	"collar.pet/familiar/internal/locale"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"os/exec"
	"time"
)

//go:embed assets/*.css assets/*.js assets/*.html assets/*.png assets/*.py assets/*.json
var assets embed.FS

func Web() http.Handler {
	root, _ := fs.Sub(assets, "assets")
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		switch r.URL.Path {
		case "/licenses.txt":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			fmt.Fprint(w, legal.License, "\n", legal.ThirdParty)
		case "/de.json":
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write(locale.German())
		case "/world-art.png":
			worldImage(w, r)
		case "/building.png":
			buildingImage(w, r)
		case "/palette-defaults.json":
			paletteDefaults(w, r)
		case "/illustrated.png":
			illustratedImage(w, r)
		case "/palette.png":
			paletteImage(w, r)
		case "/", "/habitat.html", "/habitat.js", "/world.js", "/custom.js", "/about.js", "/desk.js", "/desk.css", "/wolf.png", "/wolves.png", "/animations.json", "/living.js", "/locale.js", "/minds.js", "/habits.js", "/house.js", "/theme.js", "/global-travel.js", "/graphics.js", "/inventory.js", "/home.js":
			files.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}
func Ensure(dir, exe string) (familiar.LocalEndpoint, error) {
	check := func() (familiar.LocalEndpoint, bool) {
		ep, e := familiar.Endpoint(dir)
		if e != nil {
			return ep, false
		}
		ctx, stop := shortContext()
		defer stop()
		e = familiar.Control(ctx, ep, familiar.Command{Action: "status"}, nil)
		return ep, e == nil
	}
	if ep, ok := check(); ok {
		if e := checkEdition(dir, exe, ep); e != nil {
			return ep, e
		}
		return ep, nil
	}
	cmd := exec.Command(backendExecutable(exe), "--dir", dir, "serve")
	detach(cmd)
	if e := cmd.Start(); e != nil {
		return familiar.LocalEndpoint{}, e
	}
	_ = cmd.Process.Release()
	for i := 0; i < 60; i++ {
		time.Sleep(100 * time.Millisecond)
		if ep, ok := check(); ok {
			return ep, checkEdition(dir, exe, ep)
		}
	}
	return familiar.LocalEndpoint{}, fmt.Errorf("runtime did not start in %s; run serve in a terminal for diagnostics", dir)
}
func shortContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 500*time.Millisecond)
}
