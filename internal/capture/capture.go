// Package capture triggers screen capture, either through the Windows
// snipping tool or through the built-in selection overlay.
package capture

import (
	"context"
	"errors"
)

// ErrUnsupported is returned on platforms without screen capture support.
var ErrUnsupported = errors.New("截图功能仅支持 Windows")

// Snip dispatches to the configured capture implementation.
func Snip(ctx context.Context, mode string) ([]byte, error) {
	if mode == "custom" {
		return CustomSnip(ctx)
	}
	return SystemSnip(ctx)
}
