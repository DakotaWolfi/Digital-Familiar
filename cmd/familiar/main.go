package main

import (
	legal "collar.pet/familiar"
	"collar.pet/familiar/internal/familiar"
	"collar.pet/familiar/internal/front"
	"collar.pet/familiar/internal/update"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const usage = "familiar [--dir PATH] serve|gui|companion|install-launcher|version|travel-hub-test|status|fleet|create|rename|delete|invite|join|migrate|return-home|prepare-to-leave|evacuate|resume|config|configure|locate|home-availability|reserve|unreserve|set-home|preferences|remember|sharing|interact|chat|benchmark|request [options]"

func run(args []string) error {
	if len(args) == 2 && args[0] == "update-handoff" {
		return handoff(args[1])
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "version") {
		b := legal.About()
		fmt.Printf("%s %s (%s) · %s\n", b.Name, b.Version, b.Status, b.Repository)
		return nil
	}
	dir := os.Getenv("FAMILIAR_DIR")
	if dir == "" {
		root, e := os.UserConfigDir()
		if e != nil {
			return e
		}
		dir = filepath.Join(root, "DigitalFamiliar")
		if runtime.GOOS == "windows" && os.Getenv("LOCALAPPDATA") != "" {
			dir = filepath.Join(os.Getenv("LOCALAPPDATA"), "DigitalFamiliar")
		}
	}
	global := flag.NewFlagSet("familiar", flag.ContinueOnError)
	global.StringVar(&dir, "dir", dir, "private host directory")
	if e := global.Parse(args); e != nil {
		return e
	}
	args = global.Args()
	op := "gui"
	if len(args) > 0 {
		op = args[0]
		args = args[1:]
	}
	if op == "licenses" {
		fmt.Print(legal.License, "\n", legal.ThirdParty)
		return nil
	}
	if op == "help" || op == "--help" {
		fmt.Println(usage)
		return nil
	}
	abs, e := filepath.Abs(dir)
	if e != nil {
		return e
	}
	dir = abs
	if op == "gui" || op == "companion" || op == "start" {
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		active, e := update.Selected(dir, exe)
		if e != nil {
			return e
		}
		if active != exe {
			cmd, e := update.StartProcess(active, append([]string{"--dir", dir, op}, args...)...)
			if e != nil {
				return e
			}
			return cmd.Process.Release()
		}
		if op == "companion" {
			return front.StartCompanion(dir, exe, args)
		}
		ep, e := front.Ensure(dir, exe)
		if errors.Is(e, front.ErrUpgradeStarted) {
			return nil
		}
		if e != nil {
			return e
		}
		if op == "start" {
			return nil
		}
		return front.Launch(dir, exe, ep, len(args) == 1 && args[0] == "--after-update")
	}
	if op == "install-launcher" {
		fs := flag.NewFlagSet(op, flag.ContinueOnError)
		desktop := fs.Bool("desktop", false, "also create the desktop shortcut")
		if err := fs.Parse(args); err != nil {
			return err
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return front.InstallShortcut(dir, exe, *desktop)
	}
	if op == "habitat" {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		return front.HabitatView(dir, exe, args)
	}
	if op == "travel-hub-test" {
		fs := flag.NewFlagSet("travel-hub-test", flag.ContinueOnError)
		address := fs.String("url", "https://df-travel-hub.famosindustries.ch", "Travel Hub HTTPS address")
		if e := fs.Parse(args); e != nil {
			return e
		}
		result := familiar.TestTravelHub(context.Background(), *address)
		if e := json.NewEncoder(os.Stdout).Encode(result); e != nil {
			return e
		}
		if !result.OK {
			return errors.New(result.Category)
		}
		return nil
	}
	if op == "serve" {
		fs := flag.NewFlagSet("serve", flag.ContinueOnError)
		listen := fs.String("listen", ":47440", "peer TLS address")
		admin := fs.String("admin", "127.0.0.1:0", "loopback control address")
		reopen := fs.Bool("reopen-frontend", false, "reopen the Windows desktop frontend after a local restart")
		role := fs.String("role", "", "host role")
		name := fs.String("name", "", "display name")
		if e := fs.Parse(args); e != nil {
			return e
		}
		if *role == "" && runtime.GOOS == "windows" {
			if _, e := os.Stat(filepath.Join(dir, "host.json")); errors.Is(e, os.ErrNotExist) {
				*role = "desktop"
			}
		}
		h, e := familiar.Start(dir, *listen, *admin, front.Web())
		if e != nil {
			return e
		}
		closed := false
		defer func() {
			if !closed {
				h.Close()
			}
		}()
		if *role != "" || *name != "" {
			ctx := context.Background()
			v, _ := h.Do(ctx, familiar.Command{Action: "config"})
			cfg := v.(familiar.Config)
			if *role != "" {
				cfg.Role = *role
			}
			if *name != "" {
				cfg.Name = *name
			}
			if !reflect.DeepEqual(cfg, v.(familiar.Config)) {
				_, e = h.Do(ctx, familiar.Command{Action: "configure", Settings: &cfg})
			}
			if e != nil {
				return e
			}
		}
		fmt.Printf("%s listening at %s\n", h.ID, h.Card().Address)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		upgrading := make(chan struct{})
		ep, _ := familiar.Endpoint(dir)
		wire := *listen
		if strings.HasSuffix(wire, ":0") {
			wire = h.Listening()
		}
		h.SetUpgrade(updateHook(dir, wire, ep.URL, upgrading))
		var requested <-chan struct{}
		if runtime.GOOS != "android" && os.Getenv("INVOCATION_ID") == "" {
			requested = h.EnableLocalStop()
		}
		if *reopen && runtime.GOOS == "windows" {
			if err := reopenWindowsFrontend(dir); err != nil {
				fmt.Fprintf(os.Stderr, "Could not reopen the desktop frontend: %v\n", err)
			}
		}
		select {
		case <-ctx.Done():
		case <-upgrading:
		case <-requested:
			if h.LocalRestartRequested() {
				h.Close()
				closed = true
				return restartLocalRuntime(dir, wire, ep.URL)
			}
		}
		return nil
	}
	fs := flag.NewFlagSet(op, flag.ContinueOnError)
	c := familiar.Command{Action: op}
	fs.StringVar(&c.Via, "via", "", "run this owner workflow on a paired host")
	fs.StringVar(&c.ID, "id", "", "familiar UUID")
	fs.StringVar(&c.Target, "to", "", "destination or inference host ID")
	fs.StringVar(&c.Other, "other", "", "other familiar ID")
	fs.StringVar(&c.Text, "text", "", "message or memory")
	fs.StringVar(&c.Value, "value", "", "action setting")
	fs.StringVar(&c.Name, "name", "", "name")
	fs.StringVar(&c.Reason, "reason", "", "migration reason or preference list")
	fs.BoolVar(&c.Reserve, "reserve", false, "reserve new home slot")
	hosts := fs.String("hosts", "", "comma-separated host IDs")
	jobs := fs.String("jobs", "", "comma-separated familiar=destination pairs")
	file := fs.String("file", "-", "JSON file or - for stdin")
	timeout := fs.Duration("timeout", 90*time.Second, "command deadline")
	if e := fs.Parse(args); e != nil {
		return e
	}
	if *hosts != "" {
		c.Hosts = strings.Split(*hosts, ",")
	}
	if *jobs != "" {
		for _, j := range strings.Split(*jobs, ",") {
			k, v, _ := strings.Cut(j, "=")
			c.Jobs = append(c.Jobs, familiar.Job{ID: k, Destination: v})
		}
	}
	if op == "remember" && c.Value == "" {
		c.Value = "private"
	}
	if op == "request" || op == "configure" || op == "join" || op == "peer" {
		var r io.Reader = os.Stdin
		if *file != "-" {
			f, e := os.Open(*file)
			if e != nil {
				return e
			}
			defer f.Close()
			r = f
		}
		var dest any = &c
		switch op {
		case "configure":
			dest = &c.Settings
		case "join":
			dest = &c.Invitation
		case "peer":
			dest = &c.Card
		}
		if e := json.NewDecoder(r).Decode(dest); e != nil {
			return e
		}
	}
	ep, e := familiar.Endpoint(dir)
	if e != nil {
		return e
	}
	ctx, stop := context.WithTimeout(context.Background(), *timeout)
	defer stop()
	var out json.RawMessage
	if e = familiar.Control(ctx, ep, c, &out); e != nil {
		return e
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if e = enc.Encode(out); e != nil {
		return e
	}
	var result struct{ Ready *bool }
	_ = json.Unmarshal(out, &result)
	if result.Ready != nil && !*result.Ready {
		return errors.New("workflow incomplete; see report above")
	}
	return nil
}
func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		if exe, err := os.Executable(); err == nil && strings.EqualFold(filepath.Base(exe), "Familiar.exe") {
			front.ShowLaunchError(e)
		}
		os.Exit(1)
	}
}
