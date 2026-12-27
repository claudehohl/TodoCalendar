// Package store keeps the data in one JSON file.
//
// The file is the whole state, readable and easy to back up. It is the
// format a later web server will own: then this program talks to that server
// through the same Store interface instead of to the file.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"todocalendar/internal/model"
)

// Store loads and saves the data.
type Store interface {
	Load() (*model.Data, error)
	// Save takes a snapshot of the data at once and may write it later;
	// the caller may keep changing the data afterwards.
	Save(*model.Data)
	// Flush waits until everything saved so far is on disk and returns
	// the last write error, if any.
	Flush() error
	// Close writes anything pending and releases the store. It returns the
	// last write error, if any.
	Close() error
}

// File is a Store on a JSON file.
//
// Writes go to a temporary file next to it, which is then renamed over the
// old one: a crash never leaves half a file behind. A lock file keeps a
// second instance from writing over the first one's changes.
//
// Saving marshals on the caller's goroutine (cheap, and the data must not be
// read while the interface changes it) and writes in a goroutine of its own,
// so a slow disk never stalls the window. Only the newest snapshot waiting
// is written.
type File struct {
	path   string
	unlock func()

	mu      sync.Mutex
	pending []byte
	busy    bool
	err     error
	idle    *sync.Cond

	// OnError is called from the writing goroutine when a write fails.
	OnError func(error)
}

var ErrLocked = errors.New("the data file is in use by another instance")

// Open locks the file at path. The file itself need not exist yet.
//
// A symbolic link at path is followed once, here: writes replace the file
// by renaming a new one over it, and a rename over the link would replace
// the link itself with a plain file. So the link stays, and its target is
// what is written (and locked).
func Open(path string) (*File, error) {
	path, err := resolve(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	unlock, err := lock(path + ".lock")
	if err != nil {
		return nil, err
	}
	f := &File{path: path, unlock: unlock}
	f.idle = sync.NewCond(&f.mu)
	return f, nil
}

func (f *File) Path() string { return f.path }

// Load reads the file. A missing file is empty data.
func (f *File) Load() (*model.Data, error) {
	b, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return model.New(), nil
	}
	if err != nil {
		return nil, err
	}
	d := model.New()
	if err := json.Unmarshal(b, d); err != nil {
		return nil, fmt.Errorf("%s: %w", f.path, err)
	}
	if err := d.Check(); err != nil {
		return nil, fmt.Errorf("%s: %w", f.path, err)
	}
	return d, nil
}

func Marshal(d *model.Data) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	// Empty lists are written as [] rather than null, for other readers.
	c := *d
	if c.Todos == nil {
		c.Todos = []*model.Todo{}
	}
	if c.Series == nil {
		c.Series = []*model.Series{}
	}
	if err := enc.Encode(&c); err != nil {
		panic(err) // the types marshal unconditionally
	}
	return buf.Bytes()
}

func (f *File) Save(d *model.Data) {
	b := Marshal(d)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pending = b
	if !f.busy {
		f.busy = true
		go f.writer()
	}
}

func (f *File) writer() {
	f.mu.Lock()
	for f.pending != nil {
		b := f.pending
		f.pending = nil
		f.mu.Unlock()
		err := writeAtomic(f.path, b)
		f.mu.Lock()
		if err != nil {
			f.err = err
			if f.OnError != nil {
				go f.OnError(err)
			}
		}
	}
	f.busy = false
	f.idle.Broadcast()
	f.mu.Unlock()
}

// Flush waits until everything saved so far is on disk.
func (f *File) Flush() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for f.busy {
		f.idle.Wait()
	}
	return f.err
}

func (f *File) Close() error {
	err := f.Flush()
	if f.unlock != nil {
		f.unlock()
		f.unlock = nil
	}
	return err
}

// resolve follows symbolic links at the end of path to the file they name.
// Unlike filepath.EvalSymlinks it also takes a link whose target does not
// exist yet (a new data file in a folder of the user's choice).
func resolve(path string) (string, error) {
	for range 40 {
		fi, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			return path, nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return "", fmt.Errorf("%s: too many symbolic links", path)
}

// WriteFile writes b to path the way the data file is written: a reader,
// or the next start after a crash, sees the old file or the new one, never
// an empty or half one. It is for small files beside the data.
func WriteFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeAtomic(path, b)
}

func writeAtomic(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails harmlessly once renamed
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
