// Package web embeds the built SvelteKit application.
//
// The app is built into build/app by `make web`. build/.gitkeep keeps the
// directory present so the binary compiles without a UI build.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var build embed.FS

// Assets returns the built UI, or an empty FS if it was not built.
func Assets() fs.FS {
	sub, err := fs.Sub(build, "build/app")
	if err != nil {
		return embed.FS{}
	}
	return sub
}
