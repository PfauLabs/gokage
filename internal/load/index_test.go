package load

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/PfauLabs/gokage/internal/testproject"
)

// indexOf reads the project in dir and gives an index in which every file counts as settled,
// with a mark in place of the hashes. Whoever finds the mark has not opened the file.
func indexOf(t *testing.T, dir string) index {
	t.Helper()
	tree, err := walk(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := index{}
	for _, f := range tree {
		s, ok := stampOf(f.path, time.Now().Add(time.Hour))
		if !ok {
			t.Fatalf("%s never settles", f.path)
		}
		out[f.path] = indexed{s, digest{sum: marked}}
	}
	return out
}

var marked = [32]byte{1}

func readOne(t *testing.T, name string, known index, overlay Overlay) *treeFile {
	t.Helper()
	f := &treeFile{path: name}
	readFiles([]*treeFile{f}, known, overlay, nil)
	return f
}

func TestIndex(t *testing.T) {
	dir := testproject.New(t, testproject.Files{"a.go": "package m\n\nvar A = 1\n"})
	name := filepath.Join(dir, "a.go")
	// Two writes in a row can get the same time on Windows. The index leaves out new files for that.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(name, old, old); err != nil {
		t.Fatal(err)
	}
	known := indexOf(t, dir)
	if f := readOne(t, name, known, nil); f.sum != marked {
		t.Error("a file that stayed the same was opened")
	}
	if f := readOne(t, name, known, Overlay{name: []byte("package m\n")}); f.sum == marked || f.settled {
		t.Error("the index hides the overlay")
	}

	// The same size and the same date, as after `cp -p` or a checkout that restores dates.
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	testproject.Write(t, dir, testproject.Files{"a.go": "package m\n\nvar A = 2\n"})
	if f := readOne(t, name, known, nil); f.sum == marked {
		t.Error("an edit that keeps the size went unnoticed")
	}
	if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if f := readOne(t, name, known, nil); f.sum == marked && (runtime.GOOS == "darwin" || runtime.GOOS == "linux") {
		t.Error("an edit that keeps the size and the date went unnoticed")
	}
}

func TestIndexLeavesOutWhatMayStillChange(t *testing.T) {
	dir := testproject.New(t, testproject.Files{"a.go": "package m\n", "real/b.go": "package real\n"})
	if _, ok := stampOf(filepath.Join(dir, "a.go"), time.Now()); ok {
		t.Error("a file that was written just now counts as settled")
	}
	link := filepath.Join(dir, "b.go")
	if err := os.Symlink(filepath.Join(dir, "real", "b.go"), link); err != nil {
		t.Skip(err) // not allowed on every Windows
	}
	if _, ok := stampOf(link, time.Now().Add(time.Hour)); ok {
		t.Error("the date of a link says nothing about the file behind it")
	}
}

func TestIndexIsKept(t *testing.T) {
	dir := testproject.New(t, testproject.Files{"a.go": "package m\n", "sub/b.go": "package sub\n\nfunc B() { println() }\n"})
	store, err := openCache()
	if err != nil {
		t.Fatal(err)
	}
	p := &project{root: dir, store: store}
	tree, err := walk(dir)
	if err != nil {
		t.Fatal(err)
	}
	readFiles(tree, nil, nil, nil)
	want := index{}
	for _, f := range tree {
		f.settled = true
		want[f.path] = indexed{f.stamp, f.digest}
	}
	if err := p.writeIndex(tree); err != nil {
		t.Fatal(err)
	}
	if got := p.readIndex(); !reflect.DeepEqual(got, want) {
		t.Errorf("%v instead of %v", got, want)
	}
}
