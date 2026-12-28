// Package revision puts an earlier state of a project beside it, to compare the two.
package revision

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PfauLabs/gokage/internal/load"
)

// Base is the commit where the work tree went apart from a revision.
type Base struct {
	top, commit string
}

// Find looks up where HEAD of the repository around dir left the history of rev.
func Find(dir, rev string) (*Base, error) {
	top, err := git(dir, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("--since needs a git repository: %w", err)
	}
	b := &Base{top: strings.TrimSpace(top)}
	if _, err := git(b.top, nil, "rev-parse", "--quiet", "--verify", "--end-of-options", rev+"^{commit}"); err != nil {
		return nil, fmt.Errorf("--since: there is no commit `%s` here; a shallow clone lacks it until it is fetched, with `fetch-depth: 0` of actions/checkout for example", rev)
	}
	commit, err := git(b.top, nil, "merge-base", "--end-of-options", rev, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("--since: `%s` and HEAD have no commit in common here; a shallow clone may lack it, and `git fetch --unshallow` gets it", rev)
	}
	b.commit = strings.TrimSpace(commit)
	return b, nil
}

// CheckOut writes the repository as it was below temp, an empty directory, and returns the
// directory that root has there. Nothing is written into the repository.
//
// Files that git ignores have no history, but a build may need them, such as generated code. The
// ones of today stand in for them.
func (b *Base) CheckOut(root, temp string) (string, error) {
	prefix, err := git(root, nil, "rev-parse", "--show-prefix")
	if err != nil {
		return "", err
	}
	if temp, err = filepath.EvalSymlinks(temp); err != nil {
		return "", err
	}
	tree := filepath.Join(temp, "tree")
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(temp, "index")}
	if _, err := git(b.top, index, "read-tree", b.commit); err != nil {
		return "", err
	}
	if _, err := git(b.top, index, "checkout-index", "--all", "--prefix="+filepath.ToSlash(tree)+"/"); err != nil {
		return "", err
	}
	ignored, err := git(b.top, nil, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		return "", err
	}
	entries, err := git(b.top, index, "ls-files", "-z", "--stage")
	if err != nil {
		return "", err
	}
	names := strings.Split(ignored, "\x00")
	for entry := range strings.SplitSeq(entries, "\x00") {
		if submodule, ok := strings.CutPrefix(entry, "160000 "); ok {
			_, name, _ := strings.Cut(submodule, "\t")
			names = append(names, name)
		}
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		if err := lend(b.top, tree, filepath.FromSlash(name)); err != nil {
			return "", err
		}
	}
	return filepath.Join(tree, filepath.FromSlash(strings.TrimSpace(prefix))), nil
}

// lend copies what is at name in one directory to another that has nothing there, as far as gokage
// looks at it. Other files only have to exist, for embed patterns, and stay empty.
func lend(from, to, name string) error {
	if slices.ContainsFunc(strings.Split(filepath.Clean(name), string(filepath.Separator)), load.Skips) {
		return nil
	}
	return filepath.WalkDir(filepath.Join(from, name), func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // a submodule that is gone, or a file that a build has just deleted
		}
		if err != nil {
			return err
		}
		if d.IsDir() {
			// The directory for temporary files may be an ignored one.
			if load.Skips(d.Name()) || strings.HasPrefix(to, path+string(filepath.Separator)) {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return nil // a link leads nowhere, or to a directory
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if !hasRoom(to, rel) {
			return nil
		}
		var text []byte
		if load.Reads(d.Name()) {
			if text, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
			return err
		}
		return os.WriteFile(target, text, 0o666)
	})
}

// hasRoom tells whether nothing is at name in the older tree, and only directories are above it: a link can
// lead anywhere.
func hasRoom(tree, name string) bool {
	if _, err := os.Lstat(filepath.Join(tree, name)); err == nil {
		return false
	}
	for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
		if info, err := os.Lstat(filepath.Join(tree, dir)); err == nil && !info.IsDir() {
			return false
		}
	}
	return true
}

// git runs a command of git in dir. A git hook has set variables for its own repository and index,
// which would lead astray here.
func git(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return slices.Contains([]string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"}, name)
	}), env...)
	cmd.Env = append(cmd.Env, "GIT_LFS_SKIP_SMUDGE=1") // Git LFS would download the older files, into the repository
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("there is no `git` command on PATH")
	}
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(stderr.String()+" ("+err.Error()+")"))
	}
	return string(out), nil
}
