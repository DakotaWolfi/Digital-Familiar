package front

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"collar.pet/familiar/internal/familiar"
)

func embeddedFrame(s familiar.Summary, width, height int) *image.Gray {
	frame := image.NewGray(image.Rect(0, 0, width, height))
	draw.Draw(frame, frame.Bounds(), image.White, image.Point{}, draw.Src)
	ink := color.Gray{Y: 28}
	line := func(x, y int, value string) {
		walkLetterPixels(x, y, clampText(value, max(1, (width-x)/10)), func(x, y int) {
			draw.Draw(frame, image.Rect(x, y, x+2, y+2), image.NewUniform(ink), image.Point{}, draw.Src)
		}, 2)
	}
	line(12, 12, s.Host.Name)
	for _, t := range s.Objects {
		if t.Building == nil || t.Hidden || t.State == "stored" {
			continue
		}
		x, y := 10+t.X*(width-80)/1000, 84+t.Y*(height-150)/1000
		drawBuilding(t, func(l, top, w, h int32, c uintptr) {
			if (c&255)+(c>>8&255)+(c>>16&255) > 540 {
				return
			}
			draw.Draw(frame, image.Rect(x+int(l)*3, y+int(top)*3, x+int(l+w)*3, y+int(top+h)*3), image.NewUniform(ink), image.Point{}, draw.Src)
		})
		line(x, y+46, t.Building.Title)
	}
	companions := s.Companions()
	for i, f := range companions {
		if i >= 8 {
			break
		}
		x, y := 12+(i%4)*(width-15)/4, 40+i/4*30
		name := f.Name
		if f.Guest != nil {
			name += " · visiting"
		}
		if f.Scene.Inside != "" {
			name += " · indoors"
		}
		line(x, y, name)
		if f.Scene.Inside != "" {
			continue
		}
		posX, posY := f.Position[0], f.Position[1]
		if posX == 0 && posY == 0 {
			posX, posY = 80+(i%4)*240, 920
		}
		x, y = 5+posX*(width-48)/1000, 85+posY*(height-138)/1000
		def, exists := poses.States[poseOf(f.Activity, f.Emotion)]
		if !exists {
			def = poses.States["standing"]
		}
		for dy := range 32 {
			for dx := range 32 {
				if animalPixel(dx, def.Row*32+dy, f.Palette, strings.ToLower(f.Appearance), f.Species).A != 0 {
					frame.SetGray(x+dx, y+dy, ink)
				}
			}
		}
	}
	if len(companions) == 0 {
		line(12, 40, "No companions here")
	}
	return frame
}

func HabitatView(dir, exe string, args []string) error {
	flags := flag.NewFlagSet("habitat", flag.ContinueOnError)
	mode := flags.String("mode", "pt35", "pt35, epaper or status")
	target := flags.String("frame", "", "write a monochrome PNG instead of opening a browser")
	interval := flags.Duration("interval", 0, "PNG refresh interval (at least 15 seconds), or zero for one frame")
	browser := flags.String("browser", "", "optional local browser executable")
	width := flags.Int("width", 640, "PNG width")
	height := flags.Int("height", 480, "PNG height")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if (*mode != "pt35" && *mode != "epaper" && *mode != "status") || (*interval != 0 && *interval < 15*time.Second) || *width < 240 || *width > 1024 || *height < 200 || *height > 800 {
		return errors.New("invalid habitat mode, frame dimensions or refresh interval")
	}
	ep, e := Ensure(dir, exe)
	if e != nil {
		return e
	}
	if *target == "" {
		link := ep.URL + "/habitat.html?mode=" + *mode + "#key=" + url.QueryEscape(ep.Token)
		if *browser != "" {
			return exec.Command(*browser, link).Start()
		}
		if runtime.GOOS == "windows" {
			return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", link).Start()
		}
		return exec.Command("xdg-open", link).Start()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	for {
		var s familiar.Summary
		q, cancel := context.WithTimeout(ctx, 4*time.Second)
		e = familiar.Control(q, ep, familiar.Command{Action: "status"}, &s)
		cancel()
		if e != nil {
			return e
		}
		var out bytes.Buffer
		if e = png.Encode(&out, embeddedFrame(s, *width, *height)); e != nil {
			return e
		}
		if previous, _ := os.ReadFile(*target); !bytes.Equal(previous, out.Bytes()) {
			file, err := os.CreateTemp(filepath.Dir(*target), ".habitat-frame-*")
			if err != nil {
				return err
			}
			_, err = file.Write(out.Bytes())
			ce := file.Close()
			if err == nil {
				err = ce
			}
			if err == nil {
				err = os.Rename(file.Name(), *target)
			}
			if err != nil {
				os.Remove(file.Name())
				return err
			}
		}
		if *interval == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(*interval):
		}
	}
}
