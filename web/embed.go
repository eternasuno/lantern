//go:build !dev

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Assets returns the root of the built SPA embedded into the binary.
func Assets() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
