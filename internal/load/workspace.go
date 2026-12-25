package load

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// shadowWork writes a copy of go.work with absolute paths into dir and returns its name.
// `go list` updates go.work.sum beside the go.work it uses, even with -mod=readonly, and must
// not do that in the project.
func shadowWork(t *tool, work, dir string) (string, error) {
	out, err := t.output("work", "edit", "-json", work)
	if err != nil {
		return "", err
	}
	type module struct{ Path, Version string }
	var file struct {
		Go, Toolchain string
		Godebug       []struct{ Key, Value string }
		Use           []struct{ DiskPath string }
		Replace       []struct{ Old, New module }
	}
	if err := json.Unmarshal(out, &file); err != nil {
		return "", fmt.Errorf("read %s: %w", work, err)
	}
	root := filepath.Dir(work)
	abs := func(p string) string {
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		return fmt.Sprintf("%q", filepath.ToSlash(p))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "go %s\n", file.Go)
	if file.Toolchain != "" {
		fmt.Fprintf(&b, "toolchain %s\n", file.Toolchain)
	}
	for _, d := range file.Godebug {
		fmt.Fprintf(&b, "godebug %s=%s\n", d.Key, d.Value)
	}
	for _, u := range file.Use {
		fmt.Fprintf(&b, "use %s\n", abs(u.DiskPath))
	}
	for _, r := range file.Replace {
		to := r.New.Path + " " + r.New.Version
		if r.New.Version == "" {
			to = abs(r.New.Path)
		}
		fmt.Fprintf(&b, "replace %s %s => %s\n", r.Old.Path, r.Old.Version, to)
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return "", fmt.Errorf("copy go.work: %w", err)
	}
	shadow := filepath.Join(dir, "go.work")
	if err := writeFile(shadow, []byte(b.String())); err != nil {
		return "", fmt.Errorf("copy go.work: %w", err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.work.sum"))
	if errors.Is(err, fs.ErrNotExist) {
		return shadow, nil
	} else if err != nil {
		return "", fmt.Errorf("copy go.work.sum: %w", err)
	}
	if err := writeFile(filepath.Join(dir, "go.work.sum"), sum); err != nil {
		return "", fmt.Errorf("copy go.work.sum: %w", err)
	}
	return shadow, nil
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
