package update

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Preferences struct {
	Check, Download, Prereleases, Notify bool
	Skipped                              string
}
type Status struct {
	Preferences    Preferences
	Latest         *Release
	Stage, Message string
	Checked        time.Time
}
type Manager struct {
	mu                   sync.Mutex
	dir, version, staged string
	api                  client
	s                    Status
	busy                 bool
}

func New(dir, version string) *Manager {
	m := &Manager{dir: dir, version: version, api: github()}
	m.s.Preferences = Preferences{Check: true, Notify: true}
	if b, e := os.ReadFile(filepath.Join(dir, "update-preferences.json")); e == nil {
		_ = json.Unmarshal(b, &m.s.Preferences)
	}
	return m
}
func (m *Manager) Status() Status { m.mu.Lock(); defer m.mu.Unlock(); return m.s }
func (m *Manager) Configure(p Preferences) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy {
		return errors.New("wait for the current update operation")
	}
	if p.Skipped != "" && version(p.Skipped) == nil {
		return errors.New("invalid skipped update version")
	}
	b, _ := json.Marshal(p)
	f, e := os.CreateTemp(m.dir, ".update-preferences-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), filepath.Join(m.dir, "update-preferences.json")); e != nil {
		return e
	}
	if p.Prereleases != m.s.Preferences.Prereleases || (m.s.Latest != nil && m.s.Latest.Version == p.Skipped) {
		m.s.Latest = nil
		m.staged = ""
	}
	m.s.Preferences = p
	return nil
}
func (m *Manager) Check(ctx context.Context) error {
	m.mu.Lock()
	if m.busy {
		m.mu.Unlock()
		return errors.New("an update operation is already running")
	}
	m.s.Stage = "checking"
	m.s.Message = ""
	m.busy = true
	p := m.s.Preferences
	m.mu.Unlock()
	go func() {
		r, e := m.api.check(ctx, m.version, p)
		m.mu.Lock()
		if e != nil {
			m.s.Message = e.Error()
			m.s.Stage = "error"
		} else {
			if m.s.Latest == nil || r == nil || m.s.Latest.Version != r.Version {
				m.staged = ""
			}
			m.s.Latest = r
			if r == nil {
				m.s.Stage = "current"
			} else if m.staged != "" {
				m.s.Stage = "staged"
			} else {
				m.s.Stage = "available"
			}
		}
		m.s.Checked = time.Now()
		m.busy = false
		stage := m.s.Stage
		m.mu.Unlock()
		if stage == "available" && p.Download {
			_ = m.Download(ctx)
		}
	}()
	return nil
}
func (m *Manager) Download(ctx context.Context) error {
	m.mu.Lock()
	if m.busy || m.s.Latest == nil {
		m.mu.Unlock()
		return errors.New("an available release and idle updater are required")
	}
	r := *m.s.Latest
	m.s.Stage = "downloading"
	m.s.Message = ""
	m.busy = true
	m.mu.Unlock()
	go func() {
		dir := filepath.Join(m.dir, "update-staging")
		e := os.MkdirAll(dir, 0700)
		stage := ""
		if e == nil {
			stage, e = m.api.fetch(ctx, r, dir)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.busy = false
		if e != nil {
			m.s.Stage = "error"
			m.s.Message = e.Error()
			return
		}
		m.staged = stage
		m.s.Stage = "staged"
	}()
	return nil
}
func (m *Manager) Take() (string, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.busy || m.staged == "" || m.s.Stage != "staged" || m.s.Latest == nil {
		return "", "", errors.New("download and verify a release first")
	}
	m.busy = true
	m.s.Stage = "installing"
	return m.staged, m.s.Latest.Version, nil
}
func (m *Manager) Failed(e error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.busy = false
	m.s.Stage = "staged"
	m.s.Message = e.Error()
}
func (m *Manager) Run(ctx context.Context) {
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if m.Status().Preferences.Check {
				_ = m.Check(ctx)
			}
			timer.Reset(12 * time.Hour)
		}
	}
}
