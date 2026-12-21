package main

import (
	"embed"
	"io/fs"

	"github.com/vibrantgio/markdown/svgimage"
)

//go:embed assets
var assetsFS embed.FS

// Only embedded assets resolve; remote image URLs fall back to their alt
// text, so message bodies trigger no network I/O.
var mdImages = svgimage.New(mustSub(assetsFS, "assets"))

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
