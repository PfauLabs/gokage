package check

import (
	"os"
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

func commit(t *testing.T, dir string) {
	t.Helper()
	testproject.Git(t, dir, "add", "-A")
	testproject.Git(t, dir, "commit", "-qm", "x", "--allow-empty")
}

// expect checks dir and compares the keys of the new findings, and how many were hidden.
func expect(t *testing.T, dir, rev string, hidden int, keys ...string) {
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
	n := baseline.Hide(r, known)
	var got []string
	for _, f := range r.Findings {
		got = append(got, f.Key)
	}
	if !slices.Equal(got, keys) || n != hidden {
		t.Errorf("since %s: got %q and %d hidden, want %q and %d", rev, got, n, keys, hidden)
	}
}

func TestSince(t *testing.T) {
	dir := testproject.New(t, testproject.Files{
		"go.mod":   "module m\n\ngo 1.24\n",
		"main.go":  "package main\n\nfunc main() { used() }\n",
		"other.go": "package main\n\nfunc used() {}\n\nfunc old() {}\n",
	})
	testproject.Git(t, dir, "init", "-qb", "main")
	commit(t, dir)
	expect(t, dir, "HEAD", 1)

	// The last call goes away in one file, which leaves the function in the other one unused.
	// Lines above the old finding move it.
	testproject.Git(t, dir, "switch", "-qc", "branch")
	testproject.Write(t, dir, testproject.Files{
		"main.go":  "package main\n\nfunc main() {}\n",
		"other.go": "package main\n\n// New lines.\n\nfunc used() {}\n\nfunc old() {}\n",
	})
	commit(t, dir)
	testproject.Write(t, dir, testproject.Files{"untracked.go": "package main\n\nfunc untracked() {}\n"})
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp) // on Windows
	status := testproject.Git(t, dir, "status", "--porcelain")
	expect(t, dir, "main", 1, "m.used", "m.untracked")
	expect(t, dir, "HEAD", 2, "m.untracked")

	// What happens on main later does not count as a change of the branch.
	testproject.Git(t, dir, "stash", "-qu")
	testproject.Git(t, dir, "switch", "-q", "main")
	testproject.Write(t, dir, testproject.Files{"other.go": "package main\n\nfunc used() {}\n"})
	commit(t, dir)
	testproject.Git(t, dir, "switch", "-q", "branch")
	testproject.Git(t, dir, "stash", "pop", "-q")
	expect(t, dir, "main", 1, "m.used", "m.untracked")

	if now := testproject.Git(t, dir, "status", "--porcelain"); now != status {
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
	testproject.Git(t, repo, "init", "-qb", "main")
	commit(t, repo)
	testproject.Write(t, repo, testproject.Files{"app/new.go": "package main\n\nfunc fresh() {}\n"})
	// A hook of git points these at its own index.
	t.Setenv("GIT_DIR", ".git")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(repo, ".git", "none"))
	expect(t, filepath.Join(repo, "app"), "HEAD", 1, "m.fresh")
}

// The older state has a link out of the repository where a directory of ignored files is today, which also
// has a link to a file and the directory for temporary files.
func TestSinceWritesThroughNoLink(t *testing.T) {
	outside := t.TempDir()
	dir := testproject.New(t, testproject.Files{
		".gitignore": "gen\ntmp\n",
		"go.mod":     "module m\n\ngo 1.24\n",
		"main.go":    "package main\n\nfunc main() { made() }\n\nfunc old() {}\n",
		"made.go":    "package main\n\nfunc made() {}\n",
	})
	link := func(to, name string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Skip(err) // Windows wants a right for that
		}
	}
	link(outside, "gen")
	testproject.Git(t, dir, "init", "-qb", "main")
	testproject.Git(t, dir, "add", "-f", "gen")
	commit(t, dir)
	testproject.Git(t, dir, "rm", "-q", "gen")
	testproject.Write(t, dir, testproject.Files{"gen/x.go": "package gen\n\nfunc X() {}\n", "tmp/a": "", "new.go": "package main\n\nfunc fresh() {}\n"})
	link(filepath.Join(dir, "made.go"), filepath.Join("gen", "linked.txt"))
	t.Setenv("TMPDIR", filepath.Join(dir, "tmp"))
	if _, err := revision.Find(dir, "HEAD"); err != nil {
		t.Fatal(err)
	}
	expect(t, dir, "HEAD", 1, "m/gen.X", "m.fresh")
	if left, err := os.ReadDir(outside); err != nil || len(left) > 0 {
		t.Errorf("written through the link: %v, %v", left, err)
	}
}

func TestSinceWithoutProjectThen(t *testing.T) {
	dir := testproject.New(t, testproject.Files{"README": ""})
	testproject.Git(t, dir, "init", "-qb", "main")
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
	testproject.Git(t, dir, "init", "-qb", "main")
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

	testproject.Git(t, dir, "switch", "-q", "--orphan", "lonely")
	commit(t, dir)
	_, err = revision.Find(dir, "main")
	wants(err, "no commit in common")
}

// A comment in a Markdown file counts for every rule that reports such files, also when it runs alone.
func TestCommentsInDocuments(t *testing.T) {
	dir := testproject.New(t, testproject.Files{
		"go.mod":    "module m\n\ngo 1.24\n",
		"main.go":   "package main\n\nfunc main() {}\n",
		"tide/x.go": "package tide\n",
		"Makefile":  "build:\n",
		"README.md": "<!-- gokage:ignore phantom-example,phantom-command soon -->\n```go\nimport \"m/tide\"\n\ntide.New()\n```\n\n<!-- gokage:ignore phantom-command soon -->\n```sh\nmake tide\n```\n",
	})
	for _, r := range []*rule.Rule{rule.PhantomExample, rule.PhantomCommand} {
		res, err := Run(dir, config.Selection{Only: []*rule.Rule{r}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Findings) > 0 || res.Suppressed != 1 {
			t.Errorf("%s: %d findings, %d suppressed", r.Name, len(res.Findings), res.Suppressed)
		}
	}
}
