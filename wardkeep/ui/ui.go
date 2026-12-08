// Package ui embeds the board SPA that web/ builds (`npm run build:board`).
package ui

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// FS is the built board, rooted at its index.html.
func FS() fs.FS { return rooted(dist, "dist") }

func rooted(f fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err) // dir is a constant path, so a bad one is a programming error
	}
	return sub
}
