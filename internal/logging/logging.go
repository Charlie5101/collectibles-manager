// Package logging controls whether verbose diagnostics are written.
package logging

import "sync/atomic"

var verbose atomic.Bool

// SetVerbose enables or disables startup and screenshot timing logs.
func SetVerbose(v bool) { verbose.Store(v) }

// Verbose reports whether verbose diagnostics are enabled.
func Verbose() bool { return verbose.Load() }
