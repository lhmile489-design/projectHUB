//go:build release

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embeddedWeb embed.FS

func webAssets() fs.FS {
	web, err := fs.Sub(embeddedWeb, "dist")
	if err != nil {
		return nil
	}
	return web
}
