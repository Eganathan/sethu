//go:build !embedui

// Package ui is empty in development builds: the UI is served from ui_dir.
package ui

import "embed"

var Dist embed.FS
