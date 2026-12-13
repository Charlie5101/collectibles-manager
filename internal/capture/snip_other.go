//go:build !windows

package capture

import "context"

// SystemSnip is only available on Windows.
func SystemSnip(ctx context.Context) ([]byte, error) {
	return nil, ErrUnsupported
}

// CustomSnip is only available on Windows.
func CustomSnip(ctx context.Context) ([]byte, error) {
	return nil, ErrUnsupported
}
