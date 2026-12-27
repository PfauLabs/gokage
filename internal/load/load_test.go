package load_test

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/PfauLabs/gokage/internal/facts"
	"github.com/PfauLabs/gokage/internal/load"
	"github.com/PfauLabs/gokage/internal/testproject"
)

// files are the contents of a project by slash path.
type files = testproject.Files

func loadDir(dir string, tags []string, overlay load.Overlay) (*load.Result, error) {
	p, err := load.Open(dir)
	if err != nil {
		return nil, err
	}
	return p.Load(tags, overlay)
}

func mustLoad(t *testing.T, dir string, tags ...string) *facts.Program {
	t.Helper()
	res, err := loadDir(dir, tags, nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Program.Offered = nil // a function is equal to nothing
	return res.Program
}

// typeOf gives the type of a declaration, or "" when there is none.
func typeOf(p *facts.Program, symbol string) string {
	for _, pkg := range p.Packages {
		for _, d := range pkg.Decls {
			if pkg.Keys[d.Key] == symbol {
				return d.Type
			}
		}
	}
	return ""
}

// TestCacheGivesTheSameFacts deletes the build cache in between: the go command deletes old
// files there by itself.
func TestCacheGivesTheSameFacts(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod":      "module example.com/m\n\ngo 1.24\n",
		"a.go":        "package m\n\nimport \"example.com/m/b\"\n\nfunc A() int { return b.B() }\n",
		"a_test.go":   "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { A() }\n",
		"b/b.go":      "package b\n\nfunc B() int { return 1 }\n",
		"b/x_test.go": "package b_test\n",
	})
	buildCache := t.TempDir()
	t.Setenv("GOCACHE", buildCache)
	first := mustLoad(t, dir)
	if err := os.RemoveAll(buildCache); err != nil {
		t.Fatal(err)
	}
	if again := mustLoad(t, dir); !reflect.DeepEqual(first, again) {
		t.Errorf("the second run gives other facts:\n%+v\ninstead of\n%+v", again, first)
	}
}

// With a profile beside a command, `go list` names every package that it needs a second time.
func TestProfileOfACommand(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod":              "module example.com/m\n\ngo 1.24\n",
		"cmd/run/main.go":     "package main\n\nimport \"example.com/m/b\"\n\nfunc main() { b.B() }\n",
		"cmd/run/default.pgo": "",
		"b/b.go":              "package b\n\nfunc B() {}\n",
		"b/b_test.go":         "package b\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) { B() }\n",
	})
	var paths []string
	for _, pkg := range mustLoad(t, dir).Packages {
		paths = append(paths, pkg.Path)
	}
	if want := []string{"example.com/m/b", "example.com/m/cmd/run"}; !slices.Equal(paths, want) {
		t.Errorf("packages %q instead of %q", paths, want)
	}
}

// Several runs may want to write the same entries at the same time.
func TestRunsSideBySide(t *testing.T) {
	f := files{"go.work": "go 1.24\n\nuse ./m\n", "m/go.mod": "module example.com/m\n\ngo 1.24\n"}
	for i := range 20 {
		f[fmt.Sprintf("m/p%d/p.go", i)] = fmt.Sprintf("package p%d\n\nfunc F() int { return %d }\n", i, i)
	}
	dir := testproject.New(t, f)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := loadDir(dir, nil, nil); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if left, err := filepath.Glob(filepath.Join(os.Getenv("GOKAGE_CACHE"), "work-*")); err != nil || len(left) > 0 {
		t.Errorf("the copies of go.work are still there: %v, %v", left, err)
	}
}

func TestCacheNoticesAnEdit(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go":   "package m\n\nimport \"example.com/m/b\"\n\nfunc A() b.T { return b.B() }\n",
		"b/b.go": "package b\n\ntype T = int\n\nfunc B() T { return 0 }\n",
	})
	if got := typeOf(mustLoad(t, dir), "example.com/m.A"); got != "func()(int,)" {
		t.Fatalf("A is %q", got)
	}
	// The package of A has not changed itself.
	testproject.Write(t, dir, files{"b/b.go": "package b\n\ntype T = uint\n\nfunc B() T { return 0 }\n"})
	if got := typeOf(mustLoad(t, dir), "example.com/m.A"); got != "func()(uint,)" {
		t.Errorf("after the edit A is %q", got)
	}
}

// TestCacheKeepsImporters edits the body of a function that another package calls. Its facts do
// not depend on that, and neither may a change of what it returns go unnoticed.
func TestCacheKeepsImporters(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go":   "package m\n\nimport \"example.com/m/b\"\n\nvar A = b.B()\n",
		"b/b.go": "package b\n\nfunc B() int { return 1 }\n",
	})
	mustLoad(t, dir)
	before := entries(t)
	testproject.Write(t, dir, files{"b/b.go": "package b\n\nfunc B() int {\n\tprintln()\n\treturn 2\n}\n"})
	fresh := mustLoad(t, dir)
	if n := entries(t) - before; n != 1 {
		t.Errorf("%d new entries after an edit in one body, want 1 for its package", n)
	}
	t.Setenv("GOKAGE_CACHE", t.TempDir())
	if again := mustLoad(t, dir); !reflect.DeepEqual(fresh, again) {
		t.Errorf("without the cache the facts are\n%+v\ninstead of\n%+v", again, fresh)
	}
	testproject.Write(t, dir, files{"b/b.go": "package b\n\nfunc B() string { return \"\" }\n"})
	if got := typeOf(mustLoad(t, dir), "example.com/m.A"); got != "string" {
		t.Errorf("after a change of the result A is %q", got)
	}
}

// entries counts the entries in the cache.
func entries(t *testing.T) int {
	t.Helper()
	all, err := filepath.Glob(filepath.Join(os.Getenv("GOKAGE_CACHE"), "??", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(all)
}

func TestCacheNoticesALocalReplacement(t *testing.T) {
	dir := testproject.New(t, files{
		"app/go.mod": "module example.com/app\n\ngo 1.24\n\nrequire example.com/dep v1.0.0\n\nreplace example.com/dep => ../dep\n",
		"app/app.go": "package app\n\nimport \"example.com/dep\"\n\nfunc Get() dep.T { return dep.Zero }\n",
		"dep/go.mod": "module example.com/dep\n\ngo 1.24\n",
		"dep/dep.go": "package dep\n\nimport \"example.com/dep/inner\"\n\ntype T = inner.T\n\nvar Zero T\n",
		// app does not import this package itself.
		"dep/inner/inner.go": "package inner\n\ntype T = int\n",
	})
	app := filepath.Join(dir, "app")
	pinger := facts.MethodShape{Name: "Ping", Params: 1, Results: 1}
	before := mustLoad(t, app)
	if got := typeOf(before, "example.com/app.Get"); got != "func()(int,)" || before.Foreign[pinger] != nil {
		t.Fatalf("Get is %q, Ping is known: %t", got, before.Foreign[pinger] != nil)
	}
	testproject.Write(t, dir, files{"dep/inner/inner.go": "package inner\n\ntype T = string\n\ntype pinger interface{ Ping(int) error }\n"})
	after := mustLoad(t, app)
	if got := typeOf(after, "example.com/app.Get"); got != "func()(string,)" {
		t.Errorf("after the change Get is %q", got)
	}
	if after.Foreign[pinger] == nil {
		t.Error("the new interface of the dependency is missing")
	}

	// A new file changes the answer of `go list`, not only the content of known files.
	testproject.Write(t, dir, files{
		"dep/inner/inner.go": "package inner\n\ntype T = other\n",
		"dep/inner/other.go": "package inner\n\ntype other = bool\n",
	})
	if got := typeOf(mustLoad(t, app), "example.com/app.Get"); got != "func()(bool,)" {
		t.Errorf("with another file Get is %q", got)
	}
}

func TestCacheNoticesTheLanguageVersion(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod": "module example.com/m\n\ngo 1.22\n",
		"a.go":   "package m\n\nfunc A() {\n\tfor range 3 {\n\t}\n}\n",
	})
	mustLoad(t, dir)
	testproject.Write(t, dir, files{"go.mod": "module example.com/m\n\ngo 1.21\n"})
	_, err := loadDir(dir, nil, nil)
	var broken *load.BuildError
	if !errors.As(err, &broken) || !strings.Contains(err.Error(), "go1.22") {
		t.Errorf("Go 1.21 has no range over integers, but the error is %v", err)
	}
}

func TestCacheNoticesTags(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod":  "module example.com/m\n\ngo 1.24\n",
		"on.go":   "//go:build fast\n\npackage m\n\nfunc Speed() uint { return 2 }\n",
		"off.go":  "//go:build !fast\n\npackage m\n\nfunc Speed() int { return 1 }\n",
		"slow.go": "//go:build !fast\n\npackage m\n\nfunc OnlySlow() {}\n",
	})
	for range 2 { // the second round finds both answers in the cache
		plain, fast := mustLoad(t, dir), mustLoad(t, dir, "fast")
		if a, b := typeOf(plain, "example.com/m.Speed"), typeOf(fast, "example.com/m.Speed"); a != "func()(int,)" || b != "func()(uint,)" {
			t.Errorf("Speed is %q, and %q with the tag", a, b)
		}
		// Nothing declares it with the tag, but a file of the project names it.
		if typeOf(fast, "example.com/m.OnlySlow") != "" || !fast.Names["OnlySlow"] || plain.Names["OnlySlow"] {
			t.Errorf("OnlySlow is declared as %q; named elsewhere: %t, and %t without the tag",
				typeOf(fast, "example.com/m.OnlySlow"), fast.Names["OnlySlow"], plain.Names["OnlySlow"])
		}
	}
	res, err := loadDir(dir, []string{"fast"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(res.Config, ", tags: fast") {
		t.Errorf("the configuration is called %q", res.Config)
	}
}

func TestOverlay(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go":   "package m\n\nfunc A() int { return 1 }\n",
	})
	res, err := loadDir(dir, nil, load.Overlay{filepath.Join(dir, "a.go"): []byte("package m\n\nfunc A() string { return \"\" }\n")})
	if err != nil {
		t.Fatal(err)
	}
	if got := typeOf(res.Program, "example.com/m.A"); got != "func()(string,)" {
		t.Errorf("with the overlay A is %q", got)
	}
	if got := typeOf(mustLoad(t, dir), "example.com/m.A"); got != "func()(int,)" {
		t.Errorf("without the overlay A is %q", got)
	}
}

func TestBuildErrors(t *testing.T) {
	const mod = "module example.com/m\n\ngo 1.24\n"
	tests := []struct {
		name string
		f    files
		want string
	}{
		{"type error", files{"a/a.go": "package a\n\nfunc A() int { return \"x\" }\n"},
			`a/a.go:3:23: cannot use "x" (untyped string constant) as int value in return statement`},
		{"syntax error", files{"a.go": "package m\n\nfunc A( {}\n"}, "a.go:3:9: "},
		{"in a test", files{"a.go": "package m\n", "a_test.go": "package m\n\nvar x = missing\n"}, "a_test.go:3:9: undefined: missing"},
		{"unknown package", files{"a.go": "package m\n\nimport _ \"example.com/m/none\"\n"}, "example.com/m/none"},
		{"import cycle", files{
			"a/a.go": "package a\n\nimport _ \"example.com/m/b\"\n",
			"b/b.go": "package b\n\nimport _ \"example.com/m/a\"\n",
		}, "import cycle not allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.f["go.mod"] = mod
			dir := testproject.New(t, tt.f)
			for range 2 { // a failure must not get into the cache as an answer
				_, err := loadDir(dir, nil, nil)
				var broken *load.BuildError
				if !errors.As(err, &broken) {
					t.Fatalf("no BuildError: %v", err)
				}
				if !slices.ContainsFunc(broken.Messages, func(m string) bool { return strings.Contains(m, tt.want) }) {
					t.Errorf("%q does not contain %q", broken.Messages, tt.want)
				}
			}
		})
	}
}

// TestCgo has C functions called in a body and in the initializer of a variable. What stands
// around the calls is still there, and what the functions use is still used.
func TestCgo(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"c.go": `package m

// enum { RED = 1, BLUE = 2 };
// static int twice(int n) { return 2 * n; }
import "C"

import (
	"fmt"
	"strings"
)

var start = C.twice(4)

const (
	Red  size = C.RED
	Blue size = C.BLUE
)

var Names = map[size]string{Red: "red", Blue: strings.ToLower(blue())}

func blue() string { return "BLUE" }

type size int

func (s size) Name() string {
	switch s {
	case Red:
		return "red"
	case Blue:
		return "blue"
	}
	return ""
}

func (s size) String() string { return fmt.Sprint(int(s)) }

func Twice(n int) int { return helper(int(C.twice(C.int(n)))) }

func Show(n int) { fmt.Println(size(C.twice(C.int(n)))) }

func helper(n int) int { return n + int(start) }

// limit has a value that only C knows, and a function that uses it touches no C.
const limit = C.BLUE

type row struct{ n int }

func Limits() []row { return []row{{n: limit}, {n: 1}} }
`,
		"plain.go": "package m\n\nfunc Plain() int { return Twice(1) }\n\nfunc Empty() (Wide, bool) { return Wide{}, false }\n",
		// Nobody knows what kind of types these are.
		"types.go": `package m

// typedef struct { int n; } box;
// typedef int (*callback)(int);
import "C"

import "context"

type key struct{}

// Wide is also used where nothing else is of C.
type Wide C.box

var boxes = make(chan C.box, 1)

func Types(ctx context.Context, v any) (n int) {
	if b, ok := v.(C.box); ok {
		n = int(b.n)
	}
	if p, ok := ctx.Value(key{}).(*C.box); ok {
		n += int(p.n)
	}
	list := []C.box{{1}, C.box{n: 2}}
	for _, b := range append(list, C.box(list[0])) {
		boxes <- b
		n += int((<-boxes).n) + len(list)
	}
	if _, ok := any(C.twice(1)).(key); ok {
		return 0
	}
	switch v.(type) {
	case C.callback, *C.box:
		return -1
	}
	return n
}
`,
	})
	env, err := exec.Command("go", "env", "CGO_ENABLED", "CC").Output()
	if err != nil {
		t.Fatal(err)
	}
	enabled, cc, _ := strings.Cut(strings.TrimSpace(string(env)), "\n")
	if enabled != "1" {
		t.Skip("cgo is off")
	}
	if _, err := exec.LookPath(strings.Fields(cc)[0]); err != nil {
		t.Skip("there is no C compiler")
	}
	p := mustLoad(t, dir)
	if len(p.Packages) != 1 {
		t.Fatalf("%d packages, want 1", len(p.Packages))
	}
	pkg := p.Packages[0]
	for symbol, want := range map[string]string{
		"example.com/m.Twice": "func(int,)(int,)", "example.com/m.helper": "func(int,)(int,)", "example.com/m.Plain": "func()(int,)",
	} {
		if got := typeOf(p, symbol); got != want {
			t.Errorf("%s is %q, want %q", symbol, got, want)
		}
	}
	for from, to := range map[string]string{"Twice": "helper", "helper": "start", "Plain": "Twice", "Names": "blue"} {
		if !slices.ContainsFunc(pkg.Refs, func(r facts.Ref) bool {
			return r.From >= 0 && pkg.Keys[r.From] == "example.com/m."+from && pkg.Keys[r.To] == "example.com/m."+to
		}) {
			t.Errorf("%s does not use %s", from, to)
		}
	}
	// Show has no body in the SSA form, so the type counts as converted there.
	if !slices.ContainsFunc(pkg.Conversions, func(c facts.Conversion) bool {
		return c.Type >= 0 && pkg.Keys[c.Type] == "example.com/m.size"
	}) {
		t.Error("size is printed, and no conversion says so")
	}
}

// TestInterfaceAlias has methods that belong to no declared type.
func TestInterfaceAlias(t *testing.T) {
	p := mustLoad(t, testproject.New(t, files{
		"go.mod": "module example.com/m\n\ngo 1.24\n",
		"a.go":   "package m\n\ntype Writer = interface{ Write(n int) }\n\nfunc Use(w Writer) { w.Write(1) }\n",
	}))
	for _, d := range p.Packages[0].Decls {
		if d.Key == facts.None {
			t.Errorf("%s has no key", d.Name)
		}
	}
}

func TestOutsideOfAModule(t *testing.T) {
	dir := testproject.New(t, files{"a.go": "package a\n"})
	want := dir + " is not inside a Go module or workspace"
	if _, err := load.Open(dir); err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

func TestModuleWithoutPackages(t *testing.T) {
	dir := testproject.New(t, files{"go.mod": "module example.com/m\n\ngo 1.24\n"})
	if _, err := loadDir(dir, nil, nil); err == nil || !strings.Contains(err.Error(), "no Go packages in "+dir) {
		t.Errorf("got %v", err)
	}
}

// TestTreeStaysAsItIs uses a workspace in which `go list` writes go.work.sum: one module needs
// a newer version of a dependency than the other, and neither has its sum.
func TestTreeStaysAsItIs(t *testing.T) {
	dir := testproject.New(t, files{
		"go.work":    "go 1.24\n\nuse (\n\t./app\n\t./lib\n)\n",
		"app/go.mod": "module example.com/app\n\ngo 1.24\n\nrequire example.com/dep v1.0.0\n",
		"app/app.go": "package app\n\nimport \"example.com/dep\"\n\nfunc A() int { return dep.N }\n",
		"lib/go.mod": "module example.com/lib\n\ngo 1.24\n\nrequire example.com/mid v1.0.0\n",
		"lib/lib.go": "package lib\n\nimport \"example.com/mid\"\n\nfunc L() int { return mid.N }\n",
	})
	proxy := t.TempDir()
	publish(t, proxy, "example.com/dep", "v1.0.0", "", "package dep\n\nconst N = 1\n")
	publish(t, proxy, "example.com/dep", "v1.1.0", "", "package dep\n\nconst N = 2\n")
	// mid needs the newer dep, for a package that lib does not import.
	publish(t, proxy, "example.com/mid", "v1.0.0", "\nrequire example.com/dep v1.1.0\n", "package mid\n\nconst N = 1\n")
	t.Setenv("GOPROXY", "file:///"+strings.TrimPrefix(filepath.ToSlash(proxy), "/")) // C:/ has no slash of its own
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOFLAGS", "-modcacherw") // else the directory cannot be deleted
	for _, module := range []string{"app", "lib"} {
		runGo(t, filepath.Join(dir, module), "GOWORK=off", "get", ".")
	}

	before := snapshot(t, dir)
	mustLoad(t, dir)
	mustLoad(t, filepath.Join(dir, "app"))
	if after := snapshot(t, dir); !reflect.DeepEqual(after, before) {
		t.Errorf("the run changed the project:\n%q\nbefore it was\n%q", after, before)
	}

	// Without the precautions the file appears. If it does not, this test proves nothing.
	runGo(t, dir, "", "list", "-mod=readonly", "-deps", "work")
	if _, err := os.Stat(filepath.Join(dir, "go.work.sum")); err != nil {
		t.Errorf("go list leaves go.work.sum alone here: %v", err)
	}
}

// publish puts a version of a module into a directory that serves as GOPROXY.
func publish(t *testing.T, proxy, module, version, requires, source string) {
	t.Helper()
	mod := "module " + module + "\n\ngo 1.24\n" + requires
	at := module + "/@v/"
	testproject.Write(t, proxy, files{at + version + ".mod": mod, at + version + ".info": `{"Version":"` + version + `"}`})
	list, err := os.OpenFile(filepath.Join(proxy, filepath.FromSlash(at+"list")), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o666)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := list.WriteString(version + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := list.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(proxy, filepath.FromSlash(at+version+".zip")))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	z := zip.NewWriter(out)
	content := files{"go.mod": mod, "a.go": source}
	for name, text := range content {
		w, err := z.Create(module + "@" + version + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

func runGo(t *testing.T, dir, env string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// snapshot reads every file below dir.
func snapshot(t *testing.T, dir string) files {
	t.Helper()
	f := files{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		f[path] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}
