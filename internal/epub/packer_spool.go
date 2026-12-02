package epub

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/eternasuno/lantern/internal/domain"
)

// PrepareSpoolDir ensures the instance spool directory exists with 0700
// permissions and removes any leftover files from an unclean shutdown.
func PrepareSpoolDir(dir string) error {
	cleanDir, err := ensurePrivateSpoolDir(dir)
	if err != nil {
		return err
	}

	root, err := os.OpenRoot(cleanDir)
	if err != nil {
		return fmt.Errorf("open epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	defer func() { _ = root.Close() }()

	entries, err := readRootDir(root)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if err := root.RemoveAll(entry.Name()); err != nil {
			return fmt.Errorf("clean epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
		}
	}

	return nil
}

func ensurePrivateSpoolDir(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("create epub spool dir: empty path")
	}

	cleanDir := filepath.Clean(dir)
	if info, err := os.Lstat(cleanDir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("open epub spool dir: symlink not allowed")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("stat epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	if err := os.MkdirAll(cleanDir, 0o700); err != nil {
		return "", fmt.Errorf("create epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	if err := os.Chmod(cleanDir, 0o700); err != nil { //nolint:gosec // G302: spool directory requires owner execute bit (0700)
		return "", fmt.Errorf("chmod epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	return cleanDir, nil
}

func readRootDir(root *os.Root) ([]os.DirEntry, error) {
	dirFile, err := root.Open(".")
	if err != nil {
		return nil, fmt.Errorf("open epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	defer func() { _ = dirFile.Close() }()

	entries, err := dirFile.ReadDir(-1)
	if err != nil {
		return nil, fmt.Errorf("read epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	return entries, nil
}

type spoolStore interface {
	create() (spoolFile, error)
	open(name string) (spoolReader, error)
	remove(name string) error
}

type spoolFile interface {
	io.Writer
	io.Closer
	Name() string
}

type spoolReader interface {
	io.ReaderAt
	io.Closer
}

type dirSpool struct {
	dir string
}

func (s dirSpool) create() (spoolFile, error) {
	return os.CreateTemp(s.dir, "lantern-epub-*.spool")
}

func (s dirSpool) open(name string) (spoolReader, error) {
	root, err := os.OpenRoot(filepath.Dir(name))
	if err != nil {
		return nil, fmt.Errorf("open epub spool dir: %s", domain.SanitizeErrorText(err.Error()))
	}

	file, err := root.Open(filepath.Base(name))
	if err != nil {
		_ = root.Close()

		return nil, fmt.Errorf("open epub spool: %s", domain.SanitizeErrorText(err.Error()))
	}

	return &dirSpoolReader{File: file, root: root}, nil
}

func (s dirSpool) remove(name string) error {
	err := os.Remove(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}

type dirSpoolReader struct {
	*os.File
	root *os.Root
}

func (r *dirSpoolReader) Close() error {
	err := r.File.Close()
	_ = r.root.Close()

	return err
}

func (p *packer) appendSpooledEntries(book *draftBook, entries []compressedEntry) error {
	var addedBytes int64
	for _, entry := range entries {
		addedBytes += int64(len(entry.data))
	}

	if p.totalSpooledBytes+addedBytes > p.builder.maxJobSpoolBytes {
		return fmt.Errorf("kindle epub spool quota exceeded: %d byte limit", p.builder.maxJobSpoolBytes)
	}

	if err := p.ensureSpoolFile(book); err != nil {
		return err
	}

	for _, entry := range entries {
		if _, err := book.spoolFile.Write(entry.data); err != nil {
			return fmt.Errorf("write epub spool: %s", domain.SanitizeErrorText(err.Error()))
		}

		meta := entry.spooled
		meta.offset = book.spoolSize
		book.spoolSize += int64(len(entry.data))
		p.totalSpooledBytes += int64(len(entry.data))
		book.entries = append(book.entries, meta)
	}

	return nil
}

func (p *packer) ensureSpoolFile(book *draftBook) error {
	if book.spoolFile != nil {
		return nil
	}

	file, err := p.builder.spool.create()
	if err != nil {
		return fmt.Errorf("create epub spool: %s", domain.SanitizeErrorText(err.Error()))
	}

	book.spoolFile = file
	book.spoolPath = file.Name()

	return nil
}

func (p *packer) closeDraftSpool(cur *draftBook) error {
	if cur.spoolFile == nil {
		return nil
	}

	if err := cur.spoolFile.Close(); err != nil {
		if p.removeSpoolPath(cur.spoolPath) == nil {
			cur.spoolPath = ""
		}

		return fmt.Errorf("close epub spool: %s", domain.SanitizeErrorText(err.Error()))
	}

	cur.spoolFile = nil

	return nil
}

func (p *packer) consumeFinishedBook(item *finishedBook) error {
	item.consumed = true
	item.entries = nil

	err := p.removeSpoolPath(item.spoolPath)
	if err == nil {
		item.spoolPath = ""
	}

	return err
}

func (p *packer) closeCurrentSpool() error {
	if p.current == nil {
		return nil
	}

	var errs []error
	if p.current.spoolFile != nil {
		if err := p.current.spoolFile.Close(); err != nil {
			errs = append(errs, err)
		} else {
			p.current.spoolFile = nil
		}
	}

	if err := p.removeSpoolPath(p.current.spoolPath); err != nil {
		errs = append(errs, err)
	} else {
		p.current.spoolPath = ""
		if p.current.spoolFile == nil {
			p.current = nil
		}
	}

	return errors.Join(errs...)
}

func (p *packer) removeSpoolPath(path string) error {
	if path == "" {
		return nil
	}

	return p.builder.spool.remove(path)
}
