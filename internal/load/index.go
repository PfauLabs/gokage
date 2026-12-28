package load

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PfauLabs/gokage/internal/facts"
)

// stamp tells whether a file is still the one that was read, without opening it.
type stamp struct{ size, written, changed int64 }

// stampOf looks at a file. ok is false if the stamp says nothing: for a link, and for a file
// that changed so recently that it may do so again at the same time of the clock.
func stampOf(name string, now time.Time) (s stamp, ok bool) {
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return stamp{}, false
	}
	return stampIn(info, now)
}

func stampIn(info fs.FileInfo, now time.Time) (s stamp, ok bool) {
	s = stamp{info.Size(), info.ModTime().UnixNano(), changed(info)}
	const settled = 2 * time.Second
	return s, max(s.written, s.changed) < now.Add(-settled).UnixNano()
}

// index remembers the hashes of the files of a project by their stamps.
type index map[string]indexed

type indexed struct {
	stamp
	digest
}

// indexEntry is an index in the cache: the paths, each with a zero byte behind it, and the rest
// of each file in as many bytes.
type indexEntry struct {
	Paths string
	Files []byte
}

const indexedSize = 3*8 + 3*sha256.Size

func (p *project) indexKey() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "index %d\n%s", facts.Version, p.root))
	return hex.EncodeToString(sum[:16])
}

func (p *project) readIndex() index {
	var e indexEntry
	if !p.store.get(p.indexKey(), &e) {
		return nil
	}
	out := index{}
	files := e.Files
	for path := range strings.SplitSeq(strings.TrimSuffix(e.Paths, "\x00"), "\x00") {
		if len(files) < indexedSize {
			return nil
		}
		var f indexed
		f.size = int64(binary.LittleEndian.Uint64(files))
		f.written = int64(binary.LittleEndian.Uint64(files[8:]))
		f.changed = int64(binary.LittleEndian.Uint64(files[16:]))
		copy(f.shape[:], files[24:])
		copy(f.header[:], files[24+sha256.Size:])
		copy(f.sum[:], files[24+2*sha256.Size:])
		out[filepath.Join(p.root, path)] = f
		files = files[indexedSize:]
	}
	return out
}

func (p *project) writeIndex(tree []*treeFile) error {
	var paths strings.Builder
	var files []byte
	for _, f := range tree {
		if !f.settled {
			continue
		}
		rel, err := filepath.Rel(p.root, f.path)
		if err != nil {
			continue
		}
		paths.WriteString(rel + "\x00")
		for _, n := range []int64{f.stamp.size, f.stamp.written, f.stamp.changed} {
			files = binary.LittleEndian.AppendUint64(files, uint64(n))
		}
		for _, sum := range [][sha256.Size]byte{f.shape, f.header, f.sum} {
			files = append(files, sum[:]...)
		}
	}
	return p.store.put(p.indexKey(), &indexEntry{paths.String(), files})
}
