// Package web holds the built web app.
package web

import (
	"embed"
	"io/fs"
)

// dist is made by `make web`. A .gitkeep file in it lets the Go code compile
// before that.
//
//go:embed all:dist
var dist embed.FS

func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // the name is fixed above
	}
	return sub
}
