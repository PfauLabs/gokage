package load

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"hash"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// treeFile is a file of the project. The shape covers what `go list` reads of it.
type treeFile struct {
	path  string
	shape [sha256.Size]byte
}

// walk lists the files below dir that can matter to the go command, in lexical order.
func walk(dir string) ([]*treeFile, error) {
	var files []*treeFile
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if !d.IsDir() {
			files = append(files, &treeFile{path: path})
			return nil
		}
		if path != dir && (name[0] == '.' || name[0] == '_' || name == "testdata" || name == "node_modules") {
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the project: %w", err)
	}
	return files, nil
}

var embedDirective = []byte("//go:embed ")

// readShapes hashes what can change the answer of `go list`: module files, and each Go file up
// to the end of its imports with its embed patterns. Function bodies do not count, so an edit
// inside one keeps the cached answer.
func readShapes(files []*treeFile, overlay Overlay) {
	forEach(files, func(f *treeFile) {
		name := filepath.Base(f.path)
		isGo := strings.HasSuffix(name, ".go")
		switch {
		case isGo, name == "go.mod", name == "go.sum", name == "modules.txt", strings.HasPrefix(name, "go.work"):
		default:
			return // only its existence counts, for embed patterns
		}
		src, err := overlay.read(f.path)
		if err != nil {
			return // the go command reports unreadable files
		}
		if !isGo {
			f.shape = sha256.Sum256(src)
			return
		}
		h := sha256.New()
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "", src, parser.ImportsOnly|parser.ParseComments)
		end := len(src)
		if err == nil {
			end = fset.PositionFor(headerEnd(file), false).Offset
		}
		h.Write(src[:end])
		for rest := src[end:]; ; {
			i := bytes.Index(rest, embedDirective)
			if i < 0 {
				break
			}
			rest = rest[i:]
			line, after, _ := bytes.Cut(rest, []byte("\n"))
			h.Write(line)
			rest = after
		}
		h.Sum(f.shape[:0])
	})
}

func headerEnd(file *ast.File) token.Pos {
	end := file.Name.End()
	for _, d := range file.Decls {
		end = max(end, d.End())
	}
	return end
}

func shapeOf(h hash.Hash, files []*treeFile) string {
	for _, f := range files {
		fmt.Fprintf(h, "%s %x\n", f.path, f.shape)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// forEach runs f on every item, on as many goroutines as the program may use.
func forEach[T any](items []T, f func(T)) {
	ch := make(chan T, 64)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for x := range ch {
				f(x)
			}
		})
	}
	for _, x := range items {
		ch <- x
	}
	close(ch)
	wg.Wait()
}
