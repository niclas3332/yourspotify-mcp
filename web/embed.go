// Package web embeds the built single-page app (web/dist, built by Vite).
package web

import (
	"embed"
	"io/fs"
)

// dist contains the Vite build output. dist/.gitkeep is committed so that
// the pattern matches even when the frontend has not been built.
//
//go:embed all:dist
var dist embed.FS

// Dist returns the built SPA with index.html at its root.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is a valid, constant path
	}
	return sub
}
