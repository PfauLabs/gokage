package load

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"hash"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// treeFile is a file of the project.
type treeFile struct {
	path string
	digest
	// stamp belongs to the digest if settled is set.
	stamp   stamp
	settled bool
}

// digest is what is known about the content of a file. The shape covers what `go list` reads of
// it, the header what importers of the package see, and the sum everything. All are zero for files
// that only have to exist.
type digest struct{ shape, header, sum [sha256.Size]byte }

// walk lists the files below dir that can matter to the go command, in order of their paths.
func walk(dir string) ([]*treeFile, error) {
	var mu sync.Mutex
	var files []*treeFile
	var failed error
	for level := []string{dir}; len(level) > 0; {
		var below []string
		forEach(level, func(at string) {
			entries, err := os.ReadDir(at)
			mu.Lock()
			defer mu.Unlock()
			failed = errors.Join(failed, err)
			for _, d := range entries {
				name := d.Name()
				if !d.IsDir() {
					files = append(files, &treeFile{path: filepath.Join(at, name)})
				} else if !Skips(name) && name != "testdata" {
					below = append(below, filepath.Join(at, name))
				}
			}
		})
		level = below
	}
	if failed != nil {
		return nil, fmt.Errorf("read the project: %w", failed)
	}
	slices.SortFunc(files, func(a, b *treeFile) int { return strings.Compare(a.path, b.path) })
	return files, nil
}

// Skips tells whether neither gokage nor the go command looks into directories of this name.
func Skips(dir string) bool { return dir[0] == '.' || dir[0] == '_' || dir == "node_modules" }

// Reads tells whether gokage reads files of this name. The others only have to exist, for embed
// patterns.
func Reads(file string) bool { return isModuleFile(file) || isScanned(file) }

var embedDirective = []byte("//go:embed ")

// readFiles fills in the digests. It opens only the files that are not in the index as they are,
// and tells whether the index lacks any. The Go files that it opens are kept in opened, if there
// is one.
func readFiles(files []*treeFile, known index, overlay Overlay, opened *sync.Map) (lacking bool) {
	now := time.Now()
	var news atomic.Bool
	forEach(files, func(f *treeFile) {
		name := filepath.Base(f.path)
		if !Reads(name) {
			return
		}
		if _, replaced := overlay[f.path]; !replaced {
			f.stamp, f.settled = stampOf(f.path, now)
			if old, ok := known[f.path]; ok && old.stamp == f.stamp {
				f.digest = old.digest
				return
			}
		}
		src, err := overlay.read(f.path)
		if err != nil {
			f.settled = false
			return // the go command reports unreadable files
		}
		f.digest = digestOf(name, src)
		if opened != nil && strings.HasSuffix(name, ".go") {
			opened.Store(f.path, src)
		}
		if f.settled {
			news.Store(true)
		}
	})
	return news.Load()
}

func isModuleFile(name string) bool {
	return name == "go.mod" || name == "go.sum" || name == "modules.txt" || strings.HasPrefix(name, "go.work")
}

// digestOf hashes a file. What can change the answer of `go list` is all of a module file, and a
// Go file up to the end of its imports with its embed patterns. Function bodies do not count, so
// an edit inside one keeps the cached answer.
func digestOf(name string, src []byte) digest {
	d := digest{sum: sha256.Sum256(src)}
	switch {
	case isModuleFile(name):
		d.shape = d.sum
		return d
	case !strings.HasSuffix(name, ".go"):
		return d
	}
	d.header = headerSum(src)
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
	h.Sum(d.shape[:0])
	return d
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
