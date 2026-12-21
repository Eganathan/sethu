//go:build embedui

// Package ui carries the built UI inside release binaries (make release), so
// installing Sethu is installing one file.
package ui

import "embed"

//go:embed all:dist
var Dist embed.FS
