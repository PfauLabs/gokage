package fixtures

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestBoundary: only facts leave the packages that read Go code. Rules that looked at syntax
// or types would need the sources in memory, and the cache would be worth nothing.
func TestBoundary(t *testing.T) {
	readers := map[string]bool{"load": true, "extract": true, "fix": true, "fixtures": true}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if filepath.Ext(path) != ".go" || readers[filepath.Base(filepath.Dir(path))] {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range f.Imports {
			name := strings.Trim(spec.Path.Value, `"`)
			if name == "go/ast" || name == "go/types" || name == "go/parser" || strings.HasPrefix(name, "golang.org/x/tools/") {
				t.Errorf("%s imports %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
