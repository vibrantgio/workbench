package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
)

// It is written as the Obsidian Kanban plugin writes a board, with the front
// matter and the settings block that the plugin reads.
const newBoard = "---\n\nkanban-plugin: board\n\n---\n\n" +
	"## To Do\n\n\n\n" +
	"## In Progress\n\n\n\n" +
	"## Done\n\n\n\n" +
	"\n\n%% kanban:settings\n```\n{\"kanban-plugin\":\"board\"}\n```\n%%"

type stamp struct {
	mod  int64 // nanoseconds since the Unix epoch
	size int64
}

func stampOf(info fs.FileInfo) stamp { return stamp{mod: info.ModTime().UnixNano(), size: info.Size()} }

func openBoard(path string) (string, stamp, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", stamp{}, err
		}
		s, err := writeAtomic(path, newBoard)
		return newBoard, s, err
	}
	if err != nil {
		return "", stamp{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", stamp{}, err
	}
	return string(data), stampOf(info), nil
}

// It renames the new file over path, so that a reader sees the old file or
// the new one and never a part.
func writeAtomic(path, data string) (stamp, error) {
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return stamp{}, err
	}
	tmp := f.Name()
	_, werr := f.WriteString(data)
	if werr == nil {
		werr = f.Sync()
	}
	cerr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp, mode)
	}
	if werr == nil {
		werr = os.Rename(tmp, path)
	}
	if werr != nil {
		os.Remove(tmp)
		return stamp{}, werr
	}
	info, err := os.Stat(path)
	if err != nil {
		return stamp{}, err
	}
	return stampOf(info), nil
}

// It serialises the app's writes and its reads of the stamp, so that the
// poll never reads the app's own write again and an older write never
// replaces a newer one.
type boardFile struct {
	path string

	mu    sync.Mutex
	seen  stamp
	wrote int
}

func newBoardFile(path string, seen stamp) *boardFile {
	return &boardFile{path: path, seen: seen}
}

// A write whose seq is not above the last one written does nothing, because
// a newer content is on the disk already.
func (f *boardFile) write(seq int, data string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if seq <= f.wrote {
		return nil
	}
	s, err := writeAtomic(f.path, data)
	if err != nil {
		return err
	}
	f.seen, f.wrote = s, seq
	return nil
}

// It reports false when the file did not change or cannot be read.
func (f *boardFile) poll() (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	info, err := os.Stat(f.path)
	if err != nil || stampOf(info) == f.seen {
		return "", false
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		return "", false
	}
	f.seen = stampOf(info)
	return string(data), true
}

type FileChanged struct {
	Data string
}

const pollInterval = time.Second

func watch(f *boardFile, interval time.Duration) rx.Observable[mvu.Message] {
	reads := rx.Map(rx.Ticker(interval, interval), func(time.Time) mvu.Message {
		data, ok := f.poll()
		if !ok {
			return nil
		}
		return FileChanged{Data: data}
	})
	return reads.Filter(func(m mvu.Message) bool { return m != nil })
}

func save(f *boardFile, seq int, data string) mvu.Command {
	return mvu.Do(func() (mvu.Message, error) {
		return nil, f.write(seq, data)
	})
}
