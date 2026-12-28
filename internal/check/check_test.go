package check

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/baseline"
	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/revision"
	"github.com/PfauLabs/gokage/internal/rule"
	"github.com/PfauLabs/gokage/internal/testproject"
)

const main = "package main\n\nfunc main() { used() }\n"

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func commit(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "x", "--allow-empty")
}

// since checks dir and gives the keys of the new findings, and how many were hidden.
func since(t *testing.T, dir, rev string) ([]string, int) {
	t.Helper()
	unwired := config.Selection{Only: []*rule.Rule{rule.UnwiredCode}}
	base, err := revision.Find(dir, rev)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(dir, unwired, nil)
	if err != nil {
		t.Fatal(err)
	}
	known, err := Known(base, r.Root, unwired, nil)
	if err != nil {
		t.Fatal(err)
	}
	hidden := baseline.Hide(r, known)
	var keys []string
	for _, f := range r.Findings {
		keys = append(keys, f.Key)
	}
	return keys, hidden
}

func expect(t *testing.T, dir, rev string, hidden int, keys ...string) {
	t.Helper()
	got, n := since(t, dir, rev)
	if !slices.Equal(got, keys) || n != hidden {
		t.Errorf("since %s: got %q and %d hidden, want %q and %d", rev, got, n, keys, hidden)
	}
}

func TestSince(t *testing.T) {
	dir := testproject.New(t, testproject.Files{
		"go.mod":   "module m\n\ngo 1.24\n",
		"main.go":  main,
		"other.go": "package main\n\nfunc used() {}\n\nfunc old() {}\n",
	})
	git(t, dir, "init", "-qb", "main")
	commit(t, dir)
	expect(t, dir, "HEAD", 1)

	// The last call goes away in one file, which leaves the function in the other one unused.
	// Lines above the old finding move it.
	git(t, dir, "switch", "-qc", "branch")
	testproject.Write(t, dir, testproject.Files{
		"main.go":  "package main\n\nfunc main() {}\n",
		"other.go": "package main\n\n// New lines.\n\nfunc used() {}\n\nfunc old() {}\n",
	})
	commit(t, dir)
	testproject.Write(t, dir, testproject.Files{"untracked.go": "package main\n\nfunc untracked() {}\n"})
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp) // on Windows
	status := git(t, dir, "status", "--porcelain")
	expect(t, dir, "main", 1, "m.used", "m.untracked")
	expect(t, dir, "HEAD", 2, "m.untracked")

	// What happens on main later does not count as a change of the branch.
	git(t, dir, "stash", "-qu")
	git(t, dir, "switch", "-q", "main")
	testproject.Write(t, dir, testproject.Files{"other.go": "package main\n\nfunc used() {}\n"})
	commit(t, dir)
	git(t, dir, "switch", "-q", "branch")
	git(t, dir, "stash", "pop", "-q")
	expect(t, dir, "main", 1, "m.used", "m.untracked")

	if now := git(t, dir, "status", "--porcelain"); now != status {
		t.Errorf("the work tree has changed:\n%s", now)
	}
	if left, err := os.ReadDir(temp); err != nil || len(left) > 0 {
		t.Errorf("left behind: %v, %v", left, err)
	}
}

// The module is below the top of the repository, and compiles only with a file that git ignores.
func TestSinceBelowTheTop(t *testing.T) {
	repo := testproject.New(t, testproject.Files{
		".gitignore":        "gen/\ndist/\n",
		"app/go.mod":        "module m\n\ngo 1.24\n",
		"app/main.go":       "package main\n\nimport (\n\t_ \"embed\"\n\n\t\"m/gen\"\n)\n\n//go:embed dist/page.css\nvar page string\n\nfunc main() { println(gen.X, page) }\n\nfunc old() {}\n",
		"app/gen/x.go":      "package gen\n\nconst X = 1\n",
		"app/dist/page.css": "a {}\n",
	})
	git(t, repo, "init", "-qb", "main")
	commit(t, repo)
	testproject.Write(t, repo, testproject.Files{"app/new.go": "package main\n\nfunc fresh() {}\n"})
	// A hook of git points these at its own index.
	t.Setenv("GIT_DIR", ".git")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(repo, ".git", "none"))
	expect(t, filepath.Join(repo, "app"), "HEAD", 1, "m.fresh")
}

func TestSinceWithoutProjectThen(t *testing.T) {
	dir := testproject.New(t, testproject.Files{"README": ""})
	git(t, dir, "init", "-qb", "main")
	commit(t, dir)
	testproject.Write(t, dir, testproject.Files{"go.mod": "module m\n\ngo 1.24\n", "main.go": "package main\n\nfunc main() {}\n\nfunc fresh() {}\n"})
	expect(t, dir, "HEAD", 0, "m.fresh")
}

func TestSinceMistakes(t *testing.T) {
	dir := testproject.New(t, testproject.Files{"go.mod": "module m\n\ngo 1.24\n", "main.go": "package main\n\nfunc main() { missing() }\n"})
	wants := func(err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
	_, err := revision.Find(dir, "HEAD")
	wants(err, "needs a git repository")
	git(t, dir, "init", "-qb", "main")
	commit(t, dir)
	_, err = revision.Find(dir, "gone")
	wants(err, "no commit `gone` here")
	_, err = revision.Find(dir, "--all")
	wants(err, "no commit `--all` here")

	base, err := revision.Find(dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Known(base, dir, config.Selection{}, nil)
	wants(err, "cannot be checked as it was then")
	wants(err, "\n  main.go:3:15: undefined: missing")

	git(t, dir, "switch", "-q", "--orphan", "lonely")
	commit(t, dir)
	_, err = revision.Find(dir, "main")
	wants(err, "no commit in common")
}
