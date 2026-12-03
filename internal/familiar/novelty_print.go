package familiar

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const printConsentKey = "digital-familiar/novelty/1"

type PrintSettings struct {
	Socket                        string
	Enabled, Autonomous, AllowArt bool
	CooldownSeconds, DailyLimit   int
}

type PrintedEvent struct {
	ID, Kind, Result string
	At               int64
}

type NoveltyPrint struct {
	ID   string   `json:"id"`
	Kind string   `json:"kind"`
	Name string   `json:"name"`
	Text string   `json:"text"`
	Rows []string `json:"rows,omitempty"`
}

type PrintStatus struct {
	Settings PrintSettings
	Today    int
	Last     *PrintedEvent
	Service  string
}

type printerReply struct {
	OK     bool   `json:"ok"`
	Result string `json:"result"`
}

func printIntegration(d *Durable) bool {
	if d.PrintUI != nil {
		return *d.PrintUI
	}
	return d.Printing != nil // Existing installations keep their configuration pane.
}

func (h *Host) printIntegration(c Command) (bool, error) {
	switch c.Value {
	case "set":
		return c.Reserve, h.DB.update(func(d *Durable) error {
			d.PrintUI = &c.Reserve
			return nil
		})
	case "":
		var enabled bool
		h.DB.view(func(d *Durable) { enabled = printIntegration(d) })
		return enabled, nil
	}
	return false, errors.New("unknown integration setting")
}

func printSettings(d *Durable) PrintSettings {
	if d.Printing != nil {
		return *d.Printing
	}
	return PrintSettings{Socket: "/run/rc-printstation/station.sock", CooldownSeconds: 1800, DailyLimit: 3}
}

func configurePrinting(d *Durable, raw string) error {
	var cfg PrintSettings
	if json.Unmarshal([]byte(raw), &cfg) != nil || cfg.DailyLimit < 1 || cfg.DailyLimit > 12 || cfg.CooldownSeconds < 60 || cfg.CooldownSeconds > 86400 ||
		!filepath.IsAbs(cfg.Socket) || filepath.Clean(cfg.Socket) != cfg.Socket || filepath.Base(cfg.Socket) != "station.sock" || len(cfg.Socket) > 100 {
		return errors.New("invalid local Printstation socket or print limits")
	}
	if cfg.Enabled && (runtime.GOOS != "linux" || d.Config.Habitat != "printstation") {
		return errors.New("select the Linux FMI Printstation habitat before enabling printing")
	}
	if cfg.Autonomous && (!cfg.Enabled || cfg.CooldownSeconds < 600) {
		return errors.New("autonomous printing requires the adapter and at least ten minutes between attempts")
	}
	d.Printing = &cfg
	return nil
}

var printableSpace = regexp.MustCompile(`[^ -~]+`)

func printLine(s string, limit int) string {
	return bounded(strings.TrimSpace(printableSpace.ReplaceAllString(s, " ")), limit)
}

func printImage(t Toy) []string {
	n := t.PixelSize
	data, err := hex.DecodeString(t.Pixels)
	if err != nil || n < 4 || n > 32 || len(data) != 3*n*n || t.PixelSource == "screen" || strings.Contains(t.PixelSource, "screen") {
		return nil
	}
	var rows []string
	side := min(n, 16)
	for y := range side {
		row := make([]byte, side)
		for x := range side {
			i := 3 * (x*n/side + y*n/side*n)
			row[x] = '.'
			if 30*int(data[i])+59*int(data[i+1])+11*int(data[i+2]) < 12800 {
				row[x] = '#'
			}
		}
		rows = append(rows, string(row))
	}
	return rows
}

func permitsNovelty(f Familiar) bool {
	t := f.Preferences[printConsentKey]
	return len(t) == 1 && t[0] == "yes"
}

func portraitRows(pair bool) []string {
	rows := []string{".#....#.", ".##..##.", "########", "##.##.##", ".######.", "..####.."}
	if pair {
		for i, row := range rows {
			rows[i] = row + row
		}
	}
	return rows
}

func pendingNovelty(d *Durable) NoveltyPrint {
	cfg := printSettings(d)
	var chosen PrintedEvent
	var job NoveltyPrint
	seen := map[string]bool{}
	for _, e := range d.PrintLog {
		seen[e.ID] = true
	}
	for _, f := range d.Residents {
		if !permitsNovelty(f) {
			continue
		}
		for _, m := range f.Memories[max(0, len(f.Memories)-20):] {
			if now()-m.At > 600 || len(m.ID) != 32 || seen[m.ID] || m.At < chosen.At || m.At == chosen.At && m.ID >= chosen.ID {
				continue
			}
			candidate := NoveltyPrint{ID: m.ID, Name: printLine(f.Name, 50)}
			switch m.Kind {
			case "arrival":
				candidate.Kind, candidate.Text = "postcard", "Hello from "+printLine(d.Config.Name, 35)+"!"
			case "achievement", "personal-project":
				candidate.Kind, candidate.Text = "certificate", "Completed a virtual project."
			case "gift":
				candidate.Kind, candidate.Text = "note", "Someone was kind to me today. I think I will pass it on."
			case "play", "explore", "sit":
				friend := d.Residents[m.Other]
				// Both participants remember the same event. Only one record can
				// produce a souvenir, and both residents must allow printing.
				if cfg.AllowArt && f.ID < friend.ID && permitsNovelty(friend) {
					candidate.Kind, candidate.Text = "portrait", "A little time together in our habitat."
					candidate.Name = printLine(f.Name+" & "+friend.Name, 50)
					candidate.Rows = portraitRows(true)
				}
			case "discovery":
				t := d.Objects[m.Other]
				if cfg.AllowArt && t.Owner == f.ID && t.Kind == "pixel" {
					candidate.Rows = printImage(t)
					if len(candidate.Rows) > 0 {
						candidate.Kind, candidate.Text = "mosaic", "A small pattern from my habitat."
					}
				}
			}
			if candidate.Kind != "" {
				chosen = PrintedEvent{ID: m.ID, At: m.At}
				job = candidate
			}
		}
	}
	return job
}

func attemptAvailable(d *Durable, cfg PrintSettings) error {
	if !cfg.Enabled || d.Config.Habitat != "printstation" || d.BackupHold || d.Retirement != nil {
		return errors.New("experimental printing is disabled")
	}
	count := 0
	var last int64
	for _, e := range d.PrintLog {
		if e.At/86400 == now()/86400 {
			count++
		}
		last = max(last, e.At)
	}
	if count >= cfg.DailyLimit {
		return errors.New("daily novelty quota reached")
	}
	if now()-last < int64(cfg.CooldownSeconds) {
		return errors.New("novelty print cooldown is active")
	}
	return nil
}

func stationRequest(ctx context.Context, socket, operation string, job NoveltyPrint) (printerReply, error) {
	var response printerReply
	conn, e := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", socket)
	if e != nil {
		return response, e
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(1800 * time.Millisecond))
	msg := struct {
		Op     string       `json:"op"`
		Client string       `json:"client"`
		Args   NoveltyPrint `json:"args"`
	}{operation, "digital-familiar", job}
	if e = json.NewEncoder(conn).Encode(msg); e != nil {
		return response, e
	}
	raw, e := bufio.NewReaderSize(conn, 2048).ReadSlice('\n')
	if e != nil {
		return response, e
	}
	if e = json.Unmarshal(raw, &response); e != nil {
		return response, e
	}
	return response, nil
}

type noveltyTransport func(context.Context, string, string, NoveltyPrint) (printerReply, error)

func (h *Host) submitNovelty(ctx context.Context, manual NoveltyPrint, send noveltyTransport) error {
	if _, busy := h.activeJobs.LoadOrStore("novelty print", true); busy {
		return errors.New("novelty print is already being checked")
	}
	defer h.activeJobs.Delete("novelty print")
	var cfg PrintSettings
	var job NoveltyPrint
	var eligible bool
	h.DB.view(func(d *Durable) {
		cfg = printSettings(d)
		eligible = attemptAvailable(d, cfg) == nil
		job = manual
		if job.ID == "" && cfg.Autonomous {
			job = pendingNovelty(d)
		}
	})
	if job.ID == "" {
		return nil
	}
	if !eligible || h.routes.contact(h.ID).Conflict {
		return errors.New("novelty printing is disabled, cooling down or at its quota")
	}
	service, e := send(ctx, cfg.Socket, "familiar.novelty.status", NoveltyPrint{})
	if e != nil || !service.OK || service.Result != "ready" {
		return errors.New("Printstation unavailable or prioritising safety work")
	}
	e = h.DB.update(func(d *Durable) error {
		current := printSettings(d)
		if current != cfg {
			return errors.New("print settings changed")
		}
		if err := attemptAvailable(d, current); err != nil {
			return err
		}
		for _, entry := range d.PrintLog {
			if entry.ID == job.ID {
				return errors.New("print event already recorded")
			}
		}
		d.PrintLog = append(d.PrintLog, PrintedEvent{ID: job.ID, Kind: job.Kind, Result: "reserved", At: now()})
		d.PrintLog = d.PrintLog[max(0, len(d.PrintLog)-64):]
		return nil
	})
	if e != nil {
		return e
	}
	answer, e := send(ctx, cfg.Socket, "familiar.novelty.submit", job)
	value := "Unconfirmed. This job will not be retried."
	if e == nil && answer.OK {
		value = "Accepted by the Printstation"
	} else if e == nil {
		value = "Dropped by the Printstation"
	}
	_ = h.DB.update(func(d *Durable) error {
		for i := range d.PrintLog {
			if d.PrintLog[i].ID == job.ID {
				d.PrintLog[i].Result = value
			}
		}
		return nil
	})
	if e != nil || !answer.OK {
		return errors.New(value)
	}
	return nil
}

func (h *Host) printStatus(ctx context.Context) PrintStatus {
	var s PrintStatus
	h.DB.view(func(d *Durable) {
		s.Settings = printSettings(d)
		for _, e := range d.PrintLog {
			if e.At/86400 == now()/86400 {
				s.Today++
			}
			event := e
			s.Last = &event
		}
	})
	if !s.Settings.Enabled {
		s.Service = "Disabled"
		return s
	}
	r, e := stationRequest(ctx, s.Settings.Socket, "familiar.novelty.status", NoveltyPrint{})
	s.Service = "Printstation unavailable or adapter missing"
	if e == nil && r.OK && contains([]string{"ready", "busy", "disabled"}, r.Result) {
		s.Service = r.Result
	}
	return s
}

func (h *Host) manualNovelty(ctx context.Context, c Command) error {
	if !c.Reserve || !contains([]string{"postcard", "certificate", "note", "portrait", "test"}, c.Value) {
		return errors.New("confirm a supported novelty print")
	}
	job := NoveltyPrint{ID: id(), Kind: c.Value, Text: printLine(c.Text, 128)}
	h.DB.view(func(d *Durable) {
		job.Name = printLine(d.Config.Name, 50)
		if f, ok := d.Residents[c.ID]; ok {
			job.Name = printLine(f.Name, 50)
		}
		if job.Text == "" {
			job.Text = "A souvenir from the familiar habitat."
		}
	})
	if job.Kind == "portrait" {
		job.Rows = portraitRows(false)
	}
	return h.submitNovelty(ctx, job, stationRequest)
}
