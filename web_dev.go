//go:build !release

package main

import (
	"io/fs"
	"os"
)

func webAssets() fs.FS {
	info, err := os.Stat("dist")
	if err != nil || !info.IsDir() {
		return nil
	}
	return os.DirFS("dist")
}
