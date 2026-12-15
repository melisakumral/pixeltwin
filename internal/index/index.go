// Package index walks a directory, hashes every PNG, JPEG and GIF in it
// and stores the result in a JSON index that later runs reuse.
package index

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/melisakumral/pixeltwin/internal/imageio"
	"github.com/melisakumral/pixeltwin/internal/phash"
)

// Version is the index file format version.
const Version = 1

// Entry is one image of the index.
type Entry struct {
	Path    string    `json:"path"` // slash-separated, relative to the root
	Format  string    `json:"format,omitempty"`
	Width   int       `json:"width,omitempty"`
	Height  int       `json:"height,omitempty"`
	Bytes   int64     `json:"bytes"`
	ModTime time.Time `json:"modTime"`
	Hash    phash.Set `json:"hash"`
	Error   string    `json:"error,omitempty"`
}

// OK reports whether the entry was decoded and hashed.
func (e Entry) OK() bool { return e.Error == "" }

// Info returns the image metadata of the entry.
func (e Entry) Info() imageio.Info {
	return imageio.Info{Format: e.Format, Width: e.Width, Height: e.Height, Bytes: e.Bytes}
}

// Index is the hashed content of one directory tree.
type Index struct {
	Version int       `json:"version"`
	Root    string    `json:"root"`
	Created time.Time `json:"created"`
	Entries []Entry   `json:"entries"`
}

// Valid returns the entries that were hashed successfully.
func (x *Index) Valid() []Entry {
	out := make([]Entry, 0, len(x.Entries))
	for _, e := range x.Entries {
		if e.OK() {
			out = append(out, e)
		}
	}
	return out
}

// Abs returns the absolute file path of an entry.
func (x *Index) Abs(e Entry) string { return filepath.Join(x.Root, filepath.FromSlash(e.Path)) }

// Options tune Build.
type Options struct {
	Workers   int    // parallel decoders; default GOMAXPROCS
	MaxPixels int    // per-image pixel budget; default imageio.DefaultMaxPixels
	Previous  *Index // entries whose size and modification time match are reused
	// Progress, when set, is called after every file with the number of
	// files done and the total. Calls come from several goroutines.
	Progress func(done, total int)
	// Now stamps the index; default time.Now.
	Now func() time.Time
}

// file is a candidate found by the walk.
type file struct {
	rel  string
	size int64
	mod  time.Time
}

// walk lists the image files under root, skipping hidden directories
// and never following symbolic links.
func walk(root string) ([]file, error) {
	var out []file
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil // unreadable subtree: skip it, keep the rest
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !imageio.IsImagePath(name) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		out = append(out, file{rel: filepath.ToSlash(rel), size: fi.Size(), mod: fi.ModTime().UTC().Truncate(time.Millisecond)})
		return nil
	})
	return out, err
}

// Stamp summarises the files under root (names, sizes and modification
// times) so a watcher can tell cheaply whether a rebuild is needed.
func Stamp(root string) (string, error) {
	files, err := walk(root)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, f := range files {
		b.WriteString(f.rel)
		b.WriteByte(0)
		b.WriteString(f.mod.Format(time.RFC3339Nano))
		b.WriteByte(0)
		b.WriteString(strconv.FormatInt(f.size, 10))
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// Build walks root and hashes every image. Files whose size and
// modification time match an entry of opt.Previous are not decoded again.
// Files that fail to decode are kept with their error.
func Build(ctx context.Context, root string, opt Options) (*Index, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	files, err := walk(abs)
	if err != nil {
		return nil, err
	}
	if opt.Workers <= 0 {
		opt.Workers = runtime.GOMAXPROCS(0)
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	prev := map[string]Entry{}
	if opt.Previous != nil {
		for _, e := range opt.Previous.Entries {
			prev[e.Path] = e
		}
	}
	entries := make([]Entry, len(files))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range min(opt.Workers, max(1, len(files))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				f := files[i]
				if p, ok := prev[f.rel]; ok && p.Bytes == f.size && p.ModTime.Equal(f.mod) {
					entries[i] = p
				} else {
					entries[i] = hashFile(abs, f, opt.MaxPixels)
				}
				if opt.Progress != nil {
					mu.Lock()
					done++
					n := done
					mu.Unlock()
					opt.Progress(n, len(files))
				}
			}
		}()
	}
	var cancelled error
feed:
	for i := range files {
		select {
		case jobs <- i:
		case <-ctx.Done():
			cancelled = ctx.Err()
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if cancelled != nil {
		return nil, cancelled
	}
	slices.SortFunc(entries, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) })
	return &Index{Version: Version, Root: abs, Created: opt.Now().UTC(), Entries: entries}, nil
}

func hashFile(root string, f file, maxPixels int) Entry {
	e := Entry{Path: f.rel, Bytes: f.size, ModTime: f.mod}
	img, info, err := imageio.Decode(filepath.Join(root, filepath.FromSlash(f.rel)), maxPixels)
	e.Format, e.Width, e.Height = info.Format, info.Width, info.Height
	if err != nil {
		e.Error = err.Error()
		return e
	}
	e.Hash = phash.Compute(img)
	return e
}

// ErrBadEntry is returned by Validate for paths that leave the root.
var ErrBadEntry = errors.New("index entry escapes the root")

// Validate checks that every entry path is relative and stays inside the
// root, so an edited index file cannot point the server at other files.
func (x *Index) Validate() error {
	for _, e := range x.Entries {
		p := e.Path
		if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || filepath.IsAbs(p) ||
			path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") || filepath.VolumeName(filepath.FromSlash(p)) != "" {
			return errors.Join(ErrBadEntry, errors.New(p))
		}
	}
	return nil
}
