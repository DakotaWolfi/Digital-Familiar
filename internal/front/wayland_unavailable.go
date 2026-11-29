//go:build !windows && (!linux || android)

package front

import (
	"collar.pet/familiar/internal/familiar"
	"errors"
)

func waylandCompanion(_ string, _ familiar.LocalEndpoint, _ companionSettings) error {
	return errors.New("native Wayland companions require desktop Linux")
}
