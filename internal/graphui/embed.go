package graphui

import "embed"

// webFS holds the self-contained n8n-style Graph UI assets.
//
//go:embed web/index.html
var webFS embed.FS
