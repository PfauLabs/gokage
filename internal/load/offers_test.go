package load_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PfauLabs/gokage/internal/testproject"
)

// The cache remembers what a search found, until a file changes. A script that nothing else reads counts too.
func TestSearchIsRemembered(t *testing.T) {
	dir := testproject.New(t, files{
		"go.mod":       "module m\n\ngo 1.24\n",
		"main.go":      "package main\n\nimport \"os\"\n\nfunc main() { println(os.Getenv(\"SHIP_NAME\"), os.Getenv(\"SHIP_HOME\")) }\n",
		".env.example": "SHIP_NAME=a\nSHIP_HOME=b\nSHIP_CREW=c\n",
		"run.sh":       "echo hello\n",
		// The answer must not depend on the order in which these are found.
		"a/run.sh": "", "a/testdata/a.yml": "a: 1\n",
		"b/run.sh": "", "b/testdata/b.yml": "b: 1\n",
		"c/run.sh": "", "c/testdata/c.yml": "c: 1\n",
		"d/run.sh": "", "d/testdata/d.yml": "d: 1\n",
	})
	script := filepath.Join(dir, "run.sh")
	entries := func() int {
		names, err := filepath.Glob(filepath.Join(os.Getenv("GOKAGE_CACHE"), "??", "*"))
		if err != nil {
			t.Fatal(err)
		}
		return len(names)
	}
	offers := func() int {
		res, err := loadDir(dir, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return len(res.Program.Offered().Offers)
	}
	if n := offers(); n != 1 {
		t.Fatalf("%d offers, want SHIP_CREW", n)
	}
	time.Sleep(2100 * time.Millisecond) // the time of the last change is not for programs to set
	offers()
	before := entries()
	if before == 0 {
		t.Fatal("the cache is somewhere else")
	}
	if n := offers(); n != 1 || entries() != before {
		t.Errorf("%d offers and %d new entries when nothing has changed", n, entries()-before)
	}
	if err := os.WriteFile(script, []byte("echo $SHIP_CREW\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := offers(); n != 0 {
		t.Error("a script reads the variable now, and the old answer still counts")
	}
}
