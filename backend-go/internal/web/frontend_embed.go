//go:build embedded_frontend

package web

import (
	"embed"
	"io/fs"
)

// The packaging script copies frontend/dist to this directory before building
// with the embedded_frontend build tag.
//
//go:embed frontend
var embeddedFrontend embed.FS

var frontendFS fs.FS = embeddedFrontend
