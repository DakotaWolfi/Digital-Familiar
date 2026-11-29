package legal

import (
	_ "embed"
	"runtime"
	"runtime/debug"
	"strings"
)

//go:embed VERSION
var version string

func Version() string { return strings.TrimSpace(version) }

type BuildInfo struct{ Name, Version, Status, Repository, Releases, Issues, License, Copyright, OS, Architecture, Go, Revision string }

func About() BuildInfo {
	b := BuildInfo{"Digital Familiar", Version(), "Alpha", "https://github.com/DakotaWolfi/Digital-Familiar", "https://github.com/DakotaWolfi/Digital-Familiar/releases", "https://github.com/DakotaWolfi/Digital-Familiar/issues", "MIT", "Copyright © 2026 Digital Familiar contributors", runtime.GOOS, runtime.GOARCH, runtime.Version(), ""}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, v := range info.Settings {
			if v.Key == "vcs.revision" {
				b.Revision = v.Value
			}
		}
	}
	return b
}

// LegacyWindowsUpgrade is the PowerShell helper shipped inside the verified
// Windows executable. Native startup materializes this copy in its private
// directory so Windows can apply its normal local script execution policy.
//
//go:embed packaging/Upgrade-Familiar.ps1
var LegacyWindowsUpgrade []byte
