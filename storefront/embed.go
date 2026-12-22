// Package storefront embeds the Metal Dogs customizer page (ADR-0002).
// cmd/api passes Files to the plugin, which serves them at /customize.
package storefront

import (
	"embed"
	"io/fs"
)

//go:embed index.html css js
var embedded embed.FS

// Files holds the page files served under /customize. Tests and the README are not embedded.
var Files fs.FS = embedded
