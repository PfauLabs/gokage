package fix

import (
	"go/format"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/internal/config"
	"github.com/PfauLabs/gokage/internal/load"
	"github.com/PfauLabs/gokage/internal/rule"
)

// files are the contents of a project by slash path.
type files map[string]string

// repository commits the files and a go.mod to a new git repository.
func repository(t *testing.T, f files) string {
	t.Helper()
	dir := module(t, f)
	git(t, dir, "init", "-q")
	git(t, dir, "add", ".")
	git(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "start")
	return dir
}

func module(t *testing.T, f files) string {
	t.Helper()
	for name, value := range map[string]string{"GOKAGE_CACHE": t.TempDir(), "GOFLAGS": "", "GOWORK": "", "GIT_DIR": ""} {
		t.Setenv(name, value)
	}
	os.Unsetenv("GIT_DIR") // set above so that the test puts it back; git takes an empty one at its word
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, files{"go.mod": "module m\n\ngo 1.24\n"})
	write(t, dir, f)
	return dir
}

func write(t *testing.T, dir string, f files) {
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

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func options(dir string) Options {
	return Options{Dir: dir, Rules: config.Selection{Profiles: rule.Profiles}}
}

func mustRun(t *testing.T, o Options) *Outcome {
	t.Helper()
	out, err := Run(o)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// messages lists what was fixed, in order of the text.
func messages(out *Outcome) []string {
	var all []string
	for _, f := range out.Fixed {
		all = append(all, f.Message)
	}
	slices.Sort(all)
	return all
}

const deadCode = `// Command m prints a word.
package main

import (
	"fmt"
	"os"
	text "strings"

	"m/go-shape"
)

func main() { fmt.Println("hi") }

// report is dead, and total goes with it.
func report(s sizer) { fmt.Println(total(s), os.Args) }

func total(s sizer) int { return s.size() }

type sizer interface{ size() int }

type box struct{ n int }

func (b box) size() int { return b.n + len(text.TrimSpace(shape.Name)) }

// box is a sizer.
var _ sizer = box{}
`

func TestDeadClusterGoes(t *testing.T) {
	dir := repository(t, files{
		"main.go": deadCode,
		// The name of the package is not the end of its path.
		"go-shape/shape.go": "package shape\n\nconst Name = \"box\"\n",
	})
	out := mustRun(t, options(dir))
	if got, want := read(t, dir, "main.go"), "// Command m prints a word.\npackage main\n\nimport (\n\t\"fmt\"\n)\n\nfunc main() { fmt.Println(\"hi\") }\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := read(t, dir, "go-shape/shape.go"); got != "package shape\n" {
		t.Errorf("the constant that only the box used is still there:\n%s", got)
	}
	if !slices.Equal(out.Files, []string{"go-shape/shape.go", "main.go"}) || out.Failed != 0 || out.Left != 0 {
		t.Errorf("files %q, %d failed, %d left", out.Files, out.Failed, out.Left)
	}
	if again := mustRun(t, func() Options { o := options(dir); o.AllowDirty = true; return o }()); len(again.Fixed) > 0 {
		t.Errorf("a second run still finds %q", messages(again))
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	f := files{"main.go": deadCode, "go-shape/shape.go": "package shape\n\nconst Name = \"box\"\n"}
	dir := repository(t, f)
	write(t, dir, files{"notes.txt": "a dirty tree is no problem for a run that writes nothing"})
	o := options(dir)
	o.DryRun = true
	out := mustRun(t, o)
	if len(out.Fixed) == 0 || len(out.Files) != 2 {
		t.Errorf("a dry run says what would change, but has fixes %q in %q", messages(out), out.Files)
	}
	for name, text := range f {
		if read(t, dir, name) != text {
			t.Errorf("%s changed", name)
		}
	}
}

func TestDirtyTreeIsRefused(t *testing.T) {
	const before = "package main\n\nfunc main() {}\n\nfunc dead() {}\n"
	for name, dirt := range map[string]files{
		"changed file": {"main.go": before + "\n// more\n"},
		"new file":     {"new.go": "package main\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := repository(t, files{"main.go": before})
			write(t, dir, dirt)
			want := read(t, dir, "main.go")
			if _, err := Run(options(dir)); err == nil || !strings.Contains(err.Error(), "--allow-dirty") {
				t.Errorf("the error is %v", err)
			}
			if read(t, dir, "main.go") != want {
				t.Error("the file changed")
			}
			o := options(dir)
			o.AllowDirty = true
			if out := mustRun(t, o); len(out.Fixed) != 1 || strings.Contains(read(t, dir, "main.go"), "dead") {
				t.Errorf("with --allow-dirty it fixed %q", messages(out))
			}
		})
	}
	t.Run("no repository", func(t *testing.T) {
		dir := module(t, files{"main.go": before})
		if _, err := Run(options(dir)); err == nil || !strings.Contains(err.Error(), "is this a git repository?") {
			t.Errorf("the error is %v", err)
		}
		if read(t, dir, "main.go") != before {
			t.Error("the file changed")
		}
	})
}

// TestBrokenFixIsDropped has a function that shares its line with another one. Deleting it
// leaves a semicolon that Go does not accept.
func TestBrokenFixIsDropped(t *testing.T) {
	dir := repository(t, files{
		"0.go":    "package main\n\nfunc one() {}; func two() {}\n",
		"main.go": "package main\n\nfunc main() { two() }\n",
		"a.go":    "package main\n\nfunc first() {}\n\nvar kept = 1\n\nfunc init() { println(kept) }\n",
		"b.go":    "package main\n\nfunc second() {}\n\nfunc third() {}\n\nfunc init() {}\n",
	})
	out := mustRun(t, options(dir))
	want := []string{"`main.first` is never used", "`main.second` is never used", "`main.third` is never used"}
	if got := messages(out); !slices.Equal(got, want) {
		t.Errorf("fixed %q, want %q", got, want)
	}
	// The finding comes first, so there is a round after it has failed.
	if out.Failed != 1 || out.Left != 0 {
		t.Errorf("%d fixes failed and %d are left, want 1 and 0", out.Failed, out.Left)
	}
	if !slices.Equal(out.Files, []string{"a.go", "b.go"}) {
		t.Errorf("changed %q", out.Files)
	}
	if got := read(t, dir, "0.go"); !strings.Contains(got, "func one() {}; func two() {}") {
		t.Errorf("0.go is now\n%s", got)
	}
}

// TestTwoBrokenFixesAmongMany has more to fix than one try can do: two fixes do not compile, all
// others do, and some are found only after the first round.
func TestTwoBrokenFixesAmongMany(t *testing.T) {
	const shared = "package main\n\nfunc one() {}; func two() {}\n"
	f := files{
		"broken1.go": shared,
		"broken2.go": strings.NewReplacer("one", "three", "two", "four").Replace(shared),
		"main.go":    "package main\n\nimport \"os\"\n\nfunc main() { two(); four(); println(run() == nil) }\n\nfunc run() error {\n\t_ = os.Mkdir(\"a\", 0o777)\n\treturn os.Remove(\"b\")\n}\n",
		// Both heads use the last function, so it is a finding of its own when they are gone.
		"later.go": "package main\n\nfunc head() int { return below() }\n\nfunc other() int { return below() * 2 }\n\nfunc below() int { return 1 }\n\nfunc init() {}\n",
	}
	want := []string{"`main.below` is never used", "`main.head` is never used", "`main.other` is never used"}
	for i := range 9 {
		name := string(rune('a' + i))
		f[name+".go"] = "package main\n\nfunc dead" + name + "() {}\n\nfunc init() {}\n"
		want = append(want, "`main.dead"+name+"` is never used")
	}
	slices.Sort(want)
	dir := repository(t, f)
	out := mustRun(t, options(dir))
	if got := messages(out); !slices.Equal(got, want) {
		t.Errorf("fixed %q, want %q", got, want)
	}
	if out.Failed != 2 || out.Left != 1 {
		t.Errorf("%d fixes failed and %d are left, want 2 and 1", out.Failed, out.Left)
	}
	if len(out.Files) != 10 {
		t.Errorf("changed %q", out.Files)
	}
	for _, name := range []string{"broken1.go", "broken2.go", "main.go"} {
		if read(t, dir, name) != f[name] {
			t.Errorf("%s changed", name)
		}
	}
	if got := read(t, dir, "later.go"); got != "package main\n\nfunc init() {}\n" {
		t.Errorf("later.go is now\n%s", got)
	}
}

func TestWhatNeedsAPersonIsCounted(t *testing.T) {
	const source = "package main\n\nimport \"os\"\n\nfunc main() { println(run() == nil) }\n\nfunc run() error {\n\t_ = os.Mkdir(\"a\", 0o777)\n\treturn os.Remove(\"b\")\n}\n\nfunc checked() {}\n"
	dir := repository(t, files{
		"main.go":      source,
		"main_test.go": "package main\n\nimport \"testing\"\n\n// It must not panic.\nfunc TestIt(t *testing.T) { checked() }\n",
	})
	out := mustRun(t, options(dir))
	if len(out.Fixed) != 0 || out.Left != 2 || len(out.Files) != 0 {
		t.Errorf("fixed %q, %d left, files %q", messages(out), out.Left, out.Files)
	}
	if read(t, dir, "main.go") != source {
		t.Error("the file changed")
	}
}

// TestChangeInTheMeantime writes a file after the fixer has read it.
func TestChangeInTheMeantime(t *testing.T) {
	dir := module(t, files{"a.go": "package m\n\nfunc a() {}\n", "b.go": "package m\n\nfunc b() {}\n"})
	a, b := filepath.Join(dir, "a.go"), filepath.Join(dir, "b.go")
	f := &fixer{
		before: map[string][]byte{a: []byte(read(t, dir, "a.go")), b: []byte(read(t, dir, "b.go"))},
		now:    load.Overlay{a: []byte("package m\n"), b: []byte("package m\n")},
	}
	write(t, dir, files{"b.go": "package m\n\nfunc b() { println() }\n"})
	if err := f.write(); err == nil || !strings.Contains(err.Error(), "b.go changed while gokage was working") {
		t.Errorf("the error is %v", err)
	}
	// Not even the file before it in the alphabet is written.
	if got := read(t, dir, "a.go"); got != "package m\n\nfunc a() {}\n" {
		t.Errorf("a.go is now\n%s", got)
	}
	if got := read(t, dir, "b.go"); got != "package m\n\nfunc b() { println() }\n" {
		t.Errorf("the edit of the user is gone:\n%s", got)
	}
}

func TestFormat(t *testing.T) {
	formatted := files{
		// Without wide, the columns of the others move.
		"group.go": "package main\n\nvar (\n\ta                  = 1  // first\n\tbb                 = 22 // second\n\tveryLongNameOfAVar = \"\" // third\n)\n\nfunc init() { println(a, bb) }\n",
		"main.go":  "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() { fmt.Println() }\n\nfunc dead() { os.Exit(1) }\n",
	}
	// Nobody has run gofmt here, so the lines that stay are left as they are.
	messy := "package main\n\nfunc init()   {  println( 1 )  }\n\nfunc unused() {}\n"
	dir := repository(t, func() files { all := maps.Clone(formatted); all["messy.go"] = messy; return all }())
	mustRun(t, options(dir))
	for name := range formatted {
		got := read(t, dir, name)
		tidy, err := format.Source([]byte(got))
		if err != nil {
			t.Fatal(err)
		}
		if string(tidy) != got || got == formatted[name] {
			t.Errorf("%s is unchanged or not formatted:\n%s", name, got)
		}
	}
	if got := read(t, dir, "messy.go"); !strings.HasPrefix(got, "package main\n\nfunc init()   {  println( 1 )  }\n") || strings.Contains(got, "unused") {
		t.Errorf("messy.go is now\n%s", got)
	}
}
