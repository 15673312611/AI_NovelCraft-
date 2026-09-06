//go:build !embedded_frontend

package web

import "io/fs"

// The regular development build remains API-only. Release packaging enables
// the embedded_frontend build tag after staging the Vite output.
type emptyFrontendFS struct{}

func (emptyFrontendFS) Open(string) (fs.File, error) {
	return nil, fs.ErrNotExist
}

var frontendFS fs.FS = emptyFrontendFS{}
