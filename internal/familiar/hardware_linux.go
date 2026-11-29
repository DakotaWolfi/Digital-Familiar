//go:build linux

package familiar

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func number(s string, fallback int) int {
	n, e := strconv.Atoi(strings.TrimSpace(s))
	if e != nil {
		return fallback
	}
	return n
}
func sampleOS(p *Probe) {
	h := &p.hw
	for _, line := range strings.Split(readText("/proc/meminfo"), "\n") {
		v := strings.Fields(line)
		if len(v) < 2 {
			continue
		}
		switch v[0] {
		case "MemTotal:":
			h.TotalRAMMiB = number(v[1], -1024) / 1024
		case "MemAvailable:":
			h.FreeRAMMiB = number(v[1], -1024) / 1024
		}
	}
	if limit, e := strconv.ParseInt(readText("/sys/fs/cgroup/memory.max"), 10, 64); e == nil {
		used, e := strconv.ParseInt(readText("/sys/fs/cgroup/memory.current"), 10, 64)
		if e == nil {
			h.FreeRAMMiB = min(h.FreeRAMMiB, int(max(0, limit-used)/MiB))
			h.TotalRAMMiB = min(h.TotalRAMMiB, int(limit/MiB))
		}
	}
	var s syscall.Statfs_t
	if syscall.Statfs(p.path, &s) == nil {
		h.DiskMiB = int(s.Bavail * uint64(s.Bsize) / MiB)
	}
	vals := strings.Fields(strings.SplitN(readText("/proc/stat"), "\n", 2)[0])
	var total, idle uint64
	if len(vals) >= 6 {
		for i, v := range vals[1:min(len(vals), 9)] {
			n, _ := strconv.ParseUint(v, 10, 64)
			total += n
			if i == 3 || i == 4 {
				idle += n
			}
		}
		if p.total != 0 && total > p.total {
			h.CPUPercent = 100 * (1 - float64(idle-p.idle)/float64(total-p.total))
		}
		p.idle, p.total = idle, total
	}
	h.TemperatureC = -1
	ts, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	for _, f := range ts {
		n := number(readText(f), -1000)
		if n > 0 && n < 200000 {
			h.TemperatureC = max(h.TemperatureC, float64(n)/1000)
		}
	}
	h.BatteryPercent = -1
	h.Charging = nil
	ps, _ := filepath.Glob("/sys/class/power_supply/*")
	for _, d := range ps {
		if strings.EqualFold(readText(d+"/type"), "battery") {
			h.BatteryPercent = number(readText(d+"/capacity"), -1)
			v := readText(d + "/status")
			if v != "" && v != "Unknown" {
				ch := v == "Charging" || v == "Full"
				h.Charging = &ch
			}
			break
		}
	}
	// Optional hardware bridge written by the collar coprocessor service or Android API.
	var power struct {
		Percent                int
		TotalMiB, AvailableMiB int
		CPU                    string
		Charging               *bool
		TemperatureC           *float64
		At                     int64
	}
	if readPower(p.path, &power) && now()-power.At <= 90 && power.At <= now() && power.Percent >= 0 && power.Percent <= 100 {
		h.BatteryPercent = power.Percent
		h.Charging = power.Charging
		if power.TotalMiB > 0 && power.AvailableMiB >= 0 && power.AvailableMiB <= power.TotalMiB {
			h.TotalRAMMiB = power.TotalMiB
			h.FreeRAMMiB = power.AvailableMiB
		}
		if power.CPU != "" {
			h.CPU = power.CPU
		}
		if power.TemperatureC != nil {
			h.TemperatureC = max(h.TemperatureC, *power.TemperatureC)
		}
	}
	if h.CPU == "" {
		h.CPU = strings.TrimRight(readText("/proc/device-tree/model"), "\x00")
		if h.CPU == "" {
			f, e := os.Open("/proc/cpuinfo")
			if e == nil {
				defer f.Close()
				scan := bufio.NewScanner(f)
				for scan.Scan() {
					s := strings.SplitN(scan.Text(), ":", 2)
					if len(s) == 2 && strings.TrimSpace(s[0]) == "model name" {
						h.CPU = strings.TrimSpace(s[1])
						break
					}
				}
			}
		}
	}
}
func probeDevices(ctx context.Context) (gpu, npu, back []string) {
	for _, pattern := range []string{"/dev/dri/renderD*", "/dev/pvrsrvkm*", "/dev/nvidia[0-9]*"} {
		a, _ := filepath.Glob(pattern)
		gpu = append(gpu, a...)
	}
	for _, pattern := range []string{"/dev/vipcore*", "/dev/galcore*", "/dev/accel/accel*", "/dev/rknpu*"} {
		a, _ := filepath.Glob(pattern)
		npu = append(npu, a...)
	}
	if _, e := exec.LookPath("vpm_run"); e == nil && len(npu) > 0 {
		back = append(back, "viplite-tool-present")
	}
	if s := toolOutput(ctx, "vulkaninfo", "--summary"); strings.Contains(s, "deviceName") {
		back = append(back, "vulkan-enumerated")
	}
	if s := toolOutput(ctx, "clinfo", "-l"); strings.Contains(s, "Device #") {
		back = append(back, "opencl-enumerated")
	}
	return
}
func readPower(dir string, v any) bool {
	f, e := os.Open(filepath.Join(dir, "power.json"))
	if e != nil {
		return false
	}
	defer f.Close()
	return decode(f, v) == nil
}
func (*Probe) thermal() {} // Thermal zones are sampled alongside the other sysfs readings.

func backgroundProbe(*exec.Cmd) {}
