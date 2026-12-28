// Package testproject writes projects for tests to disk.
package testproject

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	t.Setenv("GIT_DIR", "") // so that the test puts it back; git takes an empty one at its word
	os.Unsetenv("GIT_DIR")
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

// Git runs a git command in dir and gives its output.
func Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}
