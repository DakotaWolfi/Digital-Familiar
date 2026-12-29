package familiar

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// A negative reading means the sensor did not provide a value.
type Hardware struct {
	OS, Arch, CPU                    string
	Cores                            int
	HashMiBs                         float64
	TotalRAMMiB, FreeRAMMiB, DiskMiB int
	CPUPercent, TemperatureC         float64
	BatteryPercent                   int
	Charging                         *bool
	GPUs, NPUs, Backends             []string
	InferenceTokensPerSecond         float64
	ModelGPUActive                   bool
	MeasuredAt                       int64
}
type Performance struct{ Tier, FPS, TickSeconds, MemoryWindow, Workers int }
type Probe struct {
	mu            sync.Mutex
	hw            Hardware
	path          string
	idle, total   uint64
	lastModelRate float64
	// Optional sampler override, guarded by mu; nil uses real hardware.
	sample        func(*Probe)
}

func newProbe(path string) *Probe {
	x := &Probe{path: path}
	x.hw = Hardware{OS: runtime.GOOS, Arch: runtime.GOARCH, Cores: runtime.NumCPU(), TotalRAMMiB: -1, FreeRAMMiB: -1, DiskMiB: -1, TemperatureC: -1, CPUPercent: -1, BatteryPercent: -1, Backends: []string{"cpu"}}
	buf := make([]byte, 65536)
	start := time.Now()
	n := 0
	for time.Since(start) < 12*time.Millisecond {
		h := sha256.Sum256(buf)
		copy(buf, h[:])
		n++
	}
	x.hw.HashMiBs = float64(n) / 16 / time.Since(start).Seconds()
	x.refresh()
	return x
}
func (p *Probe) refresh() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sample != nil {
		p.sample(p)
	} else {
		sampleOS(p)
	}
	p.hw.MeasuredAt = now()
	p.hw.InferenceTokensPerSecond = p.lastModelRate
}
func (p *Probe) get() Hardware { p.mu.Lock(); defer p.mu.Unlock(); return copyState(p.hw) }
func (p *Probe) rate(v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if v <= 0 {
		p.hw.ModelGPUActive = false
	}
	p.lastModelRate = v
	p.hw.InferenceTokensPerSecond = v
}
func (p *Probe) accelerators() {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	gpu, npu, back := probeDevices(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.hw.GPUs = gpu
	p.hw.NPUs = npu
	p.hw.Backends = append([]string{"cpu"}, back...)
}
func toolOutput(ctx context.Context, prog string, args ...string) string {
	cmd := exec.CommandContext(ctx, prog, args...)
	backgroundProbe(cmd)
	b, e := cmd.Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func resources(c Config, h Hardware) Performance {
	fps, tick, window, workers := 18, 35, 16, 1
	switch c.Profile {
	case "Battery Saver":
		fps, tick, window = 6, 100, 4
	case "Performance":
		fps, tick, window = 30, 18, 32
	case "Unrestricted":
		fps, tick, window = 45, 12, 48
	case "Custom":
		fps, tick = c.CustomFPS, c.CustomTickSeconds
	}
	tier := 1
	if h.FreeRAMMiB < c.ReserveRAMMiB+2*c.PerFamiliarMiB || h.HashMiBs < 25 || c.LowPower || c.Profile == "Battery Saver" || resourceFault(c, h) != "" {
		tier = 0
		fps = min(fps, 6)
		tick = max(tick, 90)
		window = min(window, 4)
	} else if c.Model.Engine != "" && h.FreeRAMMiB >= c.ReserveRAMMiB+c.Model.MinimumRAMMiB && h.InferenceTokensPerSecond > 0 {
		tier = 2
		if c.Model.Accelerated && h.ModelGPUActive && h.InferenceTokensPerSecond >= 8 && h.Cores >= 2 && c.Model.Workers > 1 {
			tier = 3
			workers = min(c.Model.Workers, max(1, h.Cores/2))
		}
	}
	return Performance{tier, fps, tick, window, workers}
}
func resourceFault(c Config, h Hardware) string {
	switch {
	case h.FreeRAMMiB < 0 || h.DiskMiB < 0:
		return "memory or storage measurement unavailable"
	case h.DiskMiB < c.ReserveDiskMiB:
		return "storage reserve reached"
	case h.CPUPercent >= float64(c.MaxCPUPercent):
		return "CPU utilisation above limit"
	case h.TemperatureC >= float64(c.MaxTempC):
		return "thermal budget exceeded"
	case h.BatteryPercent >= 0 && h.BatteryPercent < c.MinBattery && (h.Charging == nil || !*h.Charging):
		return "battery below admission threshold"
	}
	return ""
}
func recommended(c Config, h Hardware) int {
	if resourceFault(c, h) != "" {
		return 0
	}
	memory := max(0, (h.FreeRAMMiB-c.ReserveRAMMiB)/c.PerFamiliarMiB)
	disk := max(0, (h.DiskMiB-c.ReserveDiskMiB)*1024/(3*c.PerStateKiB))
	cpu := max(1, int(float64(h.Cores)*math.Max(.1, (100-math.Max(0, h.CPUPercent))/100)*math.Min(4, math.Max(1, h.HashMiBs/50))))
	if c.Profile == "Battery Saver" || c.LowPower {
		cpu = max(1, cpu/2)
	}
	return min(memory, disk, cpu)
}
func validateConfig(c Config) error {
	if !validHabitat(c.Habitat) {
		return errors.New("unknown habitat profile")
	}
	if c.Desktop != nil {
		if e := validateDesktop(*c.Desktop); e != nil {
			return e
		}
	}
	if c.Graphics != "" && !ValidGraphics(c.Graphics) {
		return errors.New("Choose Classic, Illustrated Eco, or Illustrated Full.")
	}
	if c.Scale != 0 && (c.Scale < minScale || c.Scale > maxScale) {
		return errors.New("choose a desktop size between 50 and 250 percent")
	}
	if !contains([]string{"", "en", "de"}, c.Language) {
		return errors.New("unsupported interface language")
	}
	for id, b := range c.ResidentLimits {
		if len(id) != 32 || b.RAMMiB < 1 || b.RAMMiB > 1048576 || b.StateKiB < 8 || b.StateKiB > 2048 {
			return errors.New("invalid individual resident budget")
		}
	}
	switch c.Profile {
	case "Battery Saver", "Balanced", "Performance", "Unrestricted", "Custom":
	default:
		return errors.New("unknown performance profile")
	}
	switch c.Role {
	case "general", "collar", "portable", "sanctuary", "desktop":
	default:
		return errors.New("unknown host role")
	}
	switch c.ShutdownPolicy {
	case "persist", "ask", "home", "fallback", "portable", "sanctuary":
	default:
		return errors.New("unknown shutdown policy")
	}
	if strings.TrimSpace(c.Name) == "" || len(c.Name) > 100 || c.MaxResidents < 0 || c.MaxResidents > 1024 || c.ReservedSlots < 0 || c.ReservedSlots > c.MaxResidents || c.ReserveRAMMiB < 0 || c.PerFamiliarMiB < 1 || c.PerStateKiB < 8 || c.PerStateKiB > 2048 || c.ReserveDiskMiB < 1 || c.MinBattery < 0 || c.MinBattery > 100 || c.MaxTempC < 1 || c.MaxCPUPercent < 1 || c.MaxCPUPercent > 100 || c.CustomFPS < 1 || c.CustomFPS > 60 || c.CustomTickSeconds < 1 || c.Model.Workers < 1 || c.Model.Workers > 16 || c.Model.MinimumRAMMiB < 0 {
		return errors.New("invalid capacity, model or profile limits")
	}
	if e := validateModel(c.Model); e != nil {
		return e
	}

	if c.Advertise != "" {
		if e := validAddress(c.Advertise); e != nil {
			return e
		}
	}
	return nil
}
func stateFits(c Config, f Familiar) bool {
	b, e := json.Marshal(f)
	return e == nil && len(b) <= c.budgetFor(f.ID).StateKiB*1024
}
func readText(p string) string {
	b, _ := os.ReadFile(filepath.Clean(p))
	return strings.TrimSpace(string(b))
}

func (c Config) budgetFor(id string) ResidentBudget {
	if b, ok := c.ResidentLimits[id]; ok {
		return b
	}
	return ResidentBudget{c.PerFamiliarMiB, c.PerStateKiB}
}
