package epub

import (
	"bytes"
	"fmt"
	"io/fs"
)

type memSpool struct {
	files     map[string][]byte
	next      int
	opened    []string
	removed   []string
	removeErr error
}

func (s *memSpool) create() (spoolFile, error) {
	s.next++
	name := fmt.Sprintf("spool-%d", s.next)
	s.files[name] = nil

	return &memSpoolFile{store: s, name: name}, nil
}

func (s *memSpool) open(name string) (spoolReader, error) {
	data, ok := s.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}

	s.opened = append(s.opened, name)

	return &memSpoolReader{Reader: bytes.NewReader(data)}, nil
}

func (s *memSpool) remove(name string) error {
	if s.removeErr != nil {
		return s.removeErr
	}

	delete(s.files, name)
	s.removed = append(s.removed, name)

	return nil
}

type memSpoolFile struct {
	store  *memSpool
	name   string
	closed bool
}

func (f *memSpoolFile) Name() string {
	return f.name
}

func (f *memSpoolFile) Write(data []byte) (int, error) {
	if f.closed {
		return 0, fs.ErrClosed
	}

	f.store.files[f.name] = append(f.store.files[f.name], data...)

	return len(data), nil
}

func (f *memSpoolFile) Close() error {
	if f.closed {
		return fs.ErrClosed
	}

	f.closed = true

	return nil
}

type memSpoolReader struct {
	*bytes.Reader
}

func (r *memSpoolReader) Close() error {
	return nil
}
