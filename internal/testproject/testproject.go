// Package testproject writes projects for tests to disk.
package testproject

import (
	"os"
	"path/filepath"
	"testing"
)

// Files are the contents of a project by slash path.
type Files map[string]string

// New writes the files into a new directory. The runs of one test share a cache that is empty at
// first, and nothing of the user's settings reaches them.
func New(t *testing.T, f Files) string {
	t.Helper()
	for name, value := range map[string]string{"GOKAGE_CACHE": t.TempDir(), "GOFLAGS": "", "GOWORK": "", "GOPROXY": "off"} {
		t.Setenv(name, value)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	Write(t, dir, f)
	return dir
}

// Write adds the files to a directory, or replaces them.
func Write(t *testing.T, dir string, f Files) {
	t.Helper()
	for name, text := range f {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}
