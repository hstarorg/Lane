//go:build embed

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distEmbedFS embed.FS

func DistFS() fs.FS {
	sub, _ := fs.Sub(distEmbedFS, "dist")
	return sub
}
