package load

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	keepFor    = 14 * 24 * time.Hour
	touchAfter = 24 * time.Hour
)

// cache keeps results under names that describe everything they depend on, so an entry is
// never wrong, only unused. Losing one costs time and nothing else.
type cache struct{ dir string }

// openCache uses $GOKAGE_CACHE or the user's cache directory.
func openCache() (*cache, error) {
	dir := os.Getenv("GOKAGE_CACHE")
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("no cache directory (set GOKAGE_CACHE): %w", err)
		}
		dir = filepath.Join(base, "gokage")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("cache directory: %w", err)
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return nil, fmt.Errorf("cache directory: %w", err)
	}
	return &cache{dir: dir}, nil
}

func (c *cache) file(key string) string { return filepath.Join(c.dir, key[:2], key) }

// get reads an entry into what v points to, which must be zero, and tells whether there was one.
func (c *cache) get(key string, v any) bool {
	name := c.file(key)
	data, err := os.ReadFile(name)
	if err != nil || unmarshal(data, v) != nil {
		return false
	}
	if info, err := os.Stat(name); err == nil && time.Since(info.ModTime()) > touchAfter {
		now := time.Now()
		_ = os.Chtimes(name, now, now) // an old date only makes the entry go earlier
	}
	return true
}

// put stores what v points to.
func (c *cache) put(key string, v any) error {
	data := marshal(v)
	err := writeFile(c.file(key), data)
	if errors.Is(err, fs.ErrNotExist) { // the first entry in its directory
		if err = os.MkdirAll(filepath.Dir(c.file(key)), 0o777); err == nil {
			err = writeFile(c.file(key), data)
		}
	}
	if err != nil {
		return fmt.Errorf("write cache entry: %w", err)
	}
	return nil
}

// writeFile replaces name in one step, so that another run never reads half a file. Windows
// refuses that while another run has the file open. Then the file stays: the names in the cache
// say what a file holds, so the other run has written the same.
func writeFile(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), "tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), name)
	}
	if err != nil {
		if _, missing := os.Stat(name); missing == nil {
			err = nil
		}
		return errors.Join(err, os.Remove(tmp.Name()))
	}
	return nil
}

// trim deletes entries that no run has used for a while. It looks at most once a day.
func (c *cache) trim() error {
	marker := filepath.Join(c.dir, "trimmed")
	if info, err := os.Stat(marker); err == nil && time.Since(info.ModTime()) < touchAfter {
		return nil
	}
	if err := os.WriteFile(marker, nil, 0o666); err != nil {
		return fmt.Errorf("trim the cache: %w", err)
	}
	old, err := filepath.Glob(filepath.Join(c.dir, "[0-9a-f][0-9a-f]", "*"))
	if err != nil {
		return fmt.Errorf("trim the cache: %w", err)
	}
	for _, name := range old {
		if info, err := os.Stat(name); err == nil && time.Since(info.ModTime()) > keepFor {
			_ = os.Remove(name) // another run may have been faster
		}
	}
	return nil
}
