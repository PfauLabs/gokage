// Package fixtures runs gokage on small projects and compares the text report.
//
// testdata/<rule>/<case>/ is a project with an expected.txt. testdata/<rule>/variants/<name>.edit
// is the rule's `reported` case with a few lines changed, and <name>.expected lists the
// headlines that the change takes away (-) or adds (+). A variant that changes nothing fails,
// so each one proves that a detail matters.
//
// An edit file starts with a description. Blocks follow: `--- path`, the old text, `+++` and
// the new text. The old text must occur once; an empty old text creates the file, an empty
// new text removes the lines.
//
// GOKAGE_BLESS=1 rewrites the expected files. Read the diff before you commit it.
package fixtures

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/check"
	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/report"
	"github.com/PfauLabs/gokage/internal/rule"
)

var bless = os.Getenv("GOKAGE_BLESS") != ""

func TestMain(m *testing.M) {
	cache, err := os.MkdirTemp("", "gokage-fixtures-")
	if err != nil {
		panic(err)
	}
	os.Setenv("GOKAGE_CACHE", cache)
	// The fixtures must not depend on the settings of the machine.
	os.Setenv("GOFLAGS", "")
	os.Setenv("GOWORK", "")
	code := m.Run()
	os.RemoveAll(cache)
	os.Exit(code)
}

func TestFixtures(t *testing.T) {
	rules, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		dir := filepath.Join("testdata", r.Name())
		cases, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			if c.Name() == "variants" {
				continue
			}
			t.Run(r.Name()+"/"+c.Name(), func(t *testing.T) {
				t.Parallel()
				project := copyProject(t, filepath.Join(dir, c.Name()))
				compare(t, filepath.Join(dir, c.Name(), "expected.txt"), run(t, project))
			})
		}
		edits, err := filepath.Glob(filepath.Join(dir, "variants", "*.edit"))
		if err != nil {
			t.Fatal(err)
		}
		for _, edit := range edits {
			name := strings.TrimSuffix(filepath.Base(edit), ".edit")
			t.Run(r.Name()+"/variants/"+name, func(t *testing.T) {
				t.Parallel()
				project := copyProject(t, filepath.Join(dir, "reported"))
				var before string
				if bless { // the file may be about to change
					before = run(t, copyProject(t, filepath.Join(dir, "reported")))
				} else {
					before = read(t, filepath.Join(dir, "reported", "expected.txt"))
				}
				apply(t, project, edit)
				diff := changes(before, run(t, project))
				if diff == "" {
					t.Fatal("the edit changes no finding")
				}
				compare(t, strings.TrimSuffix(edit, ".edit")+".expected", diff)
			})
		}
	}
}

// TestDeterminism runs the largest fixture from scratch with different numbers of threads.
func TestDeterminism(t *testing.T) {
	project := copyProject(t, filepath.Join("testdata", "unwired-code", "reported"))
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	first := ""
	for i, procs := range []int{1, 2, 8, 8} {
		runtime.GOMAXPROCS(procs)
		t.Setenv("GOKAGE_CACHE", t.TempDir())
		out := run(t, project)
		if i == 0 {
			first = out
		} else if out != first {
			t.Fatalf("GOMAXPROCS=%d gives another report:\n%s\ninstead of\n%s", procs, out, first)
		}
	}
}

// TestEveryRuleHasFixtures keeps rules, fixtures and pages together.
func TestEveryRuleHasFixtures(t *testing.T) {
	for _, r := range rule.All {
		for _, name := range []string{
			filepath.Join("testdata", r.Name, "reported", "expected.txt"),
			filepath.Join("..", "..", "docs", "rules", r.Name+".md"),
		} {
			if _, err := os.Stat(name); err != nil {
				t.Errorf("%s: %v", r.Name, err)
			}
		}
	}
}

func run(t *testing.T, project string) string {
	t.Helper()
	r, err := check.Run(project, config.Selection{Profiles: rule.Profiles}, nil)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range r.Findings {
		if id := f.Fingerprint(); seen[id] {
			t.Errorf("two findings of %s have the key %q", f.Rule.Name, f.Key)
		} else {
			seen[id] = true
		}
	}
	var out bytes.Buffer
	if err := report.Text(&out, r, false); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func copyProject(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	// macOS and Windows have temporary directories with a second name.
	to, err := filepath.EvalSymlinks(to)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(to, "expected.txt")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return to
}

func read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

func compare(t *testing.T, name, got string) {
	t.Helper()
	if bless {
		if err := os.WriteFile(name, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want := ""
	if _, err := os.Stat(name); err == nil {
		want = read(t, name)
	}
	if got != want {
		t.Errorf("%s differs (GOKAGE_BLESS=1 accepts):\n%s", name, got)
	}
}

func apply(t *testing.T, project, edit string) {
	t.Helper()
	description, rest, ok := strings.Cut(read(t, edit), "\n--- ")
	if !ok || strings.TrimSpace(description) == "" {
		t.Fatalf("%s needs a description and a block", edit)
	}
	for block := range strings.SplitSeq(rest, "\n--- ") {
		path, body, _ := strings.Cut(block, "\n")
		oldText, newText, ok := strings.Cut("\n"+body, "\n+++\n")
		if !ok {
			t.Fatalf("%s: the block for %s has no +++ line", edit, path)
		}
		oldText = strings.TrimPrefix(oldText, "\n")
		newText = strings.TrimSuffix(newText, "\n")
		name := filepath.Join(project, filepath.FromSlash(path))
		if oldText == "" {
			if _, err := os.Stat(name); err == nil {
				t.Fatalf("%s: %s exists, so the old text must not be empty", edit, path)
			}
			if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
				t.Fatal(err)
			}
			writeFile(t, name, newText+"\n")
			continue
		}
		source := read(t, name)
		if n := strings.Count(source, oldText); n != 1 {
			t.Fatalf("%s: the old text occurs %d times in %s", edit, n, path)
		}
		writeFile(t, name, strings.Replace(source, oldText, newText, 1))
	}
}

func writeFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// changes lists the headlines that only one of the reports has. Places are left out, because
// an edit moves the lines below it.
func changes(before, after string) string {
	count := map[string]int{}
	headlines := func(report string, n int) {
		for line := range strings.Lines(report) {
			for _, start := range []string{"error[", "warning[", "note: "} {
				if strings.HasPrefix(line, start) {
					count[strings.TrimSpace(line)] += n
				}
			}
		}
	}
	headlines(before, -1)
	headlines(after, 1)
	var out []string
	for line, n := range count {
		sign := "+ "
		if n < 0 {
			sign, n = "- ", -n
		}
		for range n {
			out = append(out, sign+line+"\n")
		}
	}
	// Findings that go come first.
	slices.SortFunc(out, func(a, b string) int { return strings.Compare(flip(a), flip(b)) })
	return strings.Join(out, "")
}

func flip(line string) string {
	if line[0] == '-' {
		return "0" + line
	}
	return "1" + line
}

// TestFixtureFiles catches leftovers such as an .expected file without its edit.
func TestFixtureFiles(t *testing.T) {
	err := filepath.WalkDir("testdata", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if base, ok := strings.CutSuffix(path, ".expected"); ok {
			if _, err := os.Stat(base + ".edit"); err != nil {
				return fmt.Errorf("%s has no edit file", path)
			}
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}
