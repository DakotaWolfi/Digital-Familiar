package familiar

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// DesktopReport counts window eligibility and display geometry, without names,
// credentials, serial numbers or saved companion state.
type DesktopReport struct {
	At                                        int64
	Mode                                      string
	Residents, Expected, Actual, WindowFaults int
	Hidden, Indoors, NoDisplay                int
	Displays                                  [][4]int
	Stale                                     bool
}

func (h *Host) desktopReport() DesktopReport {
	b, err := os.ReadFile(filepath.Join(h.Dir, "desktop-renderer.json"))
	var report DesktopReport
	if err != nil || len(b) > 16384 || json.Unmarshal(b, &report) != nil {
		return DesktopReport{Stale: true}
	}
	report.Stale = time.Since(time.Unix(report.At, 0)) > 30*time.Second
	return report
}
