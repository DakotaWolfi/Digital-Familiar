package familiar

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func sampleOS(p *Probe) {
	h := &p.hw
	var m struct {
		Length, Load                                                uint32
		Total, Free, Page, FreePage, Virtual, FreeVirtual, Extended uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	if r, _, _ := kernel.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); r != 0 {
		h.TotalRAMMiB = int(m.Total / MiB)
		h.FreeRAMMiB = int(m.Free / MiB)
	}
	d, _ := syscall.UTF16PtrFromString(p.path)
	var free, total, all uint64
	if r, _, _ := kernel.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&all))); r != 0 {
		h.DiskMiB = int(free / MiB)
	}
	var idle, k, user uint64
	if r, _, _ := kernel.NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&user))); r != 0 {
		if k+user > p.total && p.total != 0 {
			h.CPUPercent = 100 * (1 - float64(idle-p.idle)/float64(k+user-p.total))
		}
		p.idle, p.total = idle, k+user
	}
	var b struct {
		AC, Flags, Percent, Saver byte
		Left, Full                uint32
	}
	h.BatteryPercent = -1
	h.Charging = nil
	if r, _, _ := kernel.NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&b))); r != 0 && b.Flags != 128 && b.Percent <= 100 {
		h.BatteryPercent = int(b.Percent)
		if b.AC < 2 {
			c := b.AC == 1
			h.Charging = &c
		}
	}
	h.CPU = os.Getenv("PROCESSOR_IDENTIFIER")
}
func probeDevices(ctx context.Context) (gpu, npu, back []string) {
	s := toolOutput(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-CimInstance Win32_VideoController | ForEach-Object { $_.Name }")
	if s != "" {
		gpu = strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	}
	if s := toolOutput(ctx, "nvidia-smi", "--query-gpu=name", "--format=csv,noheader"); s != "" {
		back = append(back, "nvidia-driver")
	}
	if s := toolOutput(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-PnpDevice -PresentOnly -Class ComputeAccelerator -ErrorAction SilentlyContinue | Select-Object -ExpandProperty FriendlyName"); s != "" {
		npu = strings.Split(strings.ReplaceAll(s, "\r", ""), "\n")
	}
	return
}
func (p *Probe) thermal() {
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	t := toolOutput(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "Get-CimInstance -Namespace root/wmi -Class MSAcpi_ThermalZoneTemperature -ErrorAction SilentlyContinue | Select-Object -ExpandProperty CurrentTemperature")
	maxC := -1.0
	for _, v := range strings.Fields(t) {
		n, e := strconv.ParseFloat(v, 64)
		if e == nil && n > 2731 && n < 4200 {
			maxC = max(maxC, n/10-273.15)
		}
	}
	p.mu.Lock()
	p.hw.TemperatureC = maxC
	p.mu.Unlock()
}

func backgroundProbe(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
