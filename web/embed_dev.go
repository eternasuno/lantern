//go:build dev

package web

import "io/fs"

// Assets returns an empty FS in dev builds: Vite serves the SPA, so web/dist
// does not have to exist and every static request answers 404.
func Assets() (fs.FS, error) {
	return emptyFS{}, nil
}

type emptyFS struct{}

func (emptyFS) Open(name string) (fs.File, error) {
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}
