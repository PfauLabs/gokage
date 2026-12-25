package load

import (
	"io/fs"
	"syscall"
)

// changed is when anything about a file changed last. Unlike the time of the last write, no
// program can set it.
func changed(info fs.FileInfo) int64 {
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		return s.Ctimespec.Nano()
	}
	return 0
}
