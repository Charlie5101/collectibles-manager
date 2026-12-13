package web

import "embed"

// FS holds the embedded web UI.
//
//go:embed index.html app.js style.css icon.svg
var FS embed.FS
