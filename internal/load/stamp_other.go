//go:build !darwin && !linux

package load

import "io/fs"

// changed is not known here, so the size and the time of the last write have to do.
func changed(fs.FileInfo) int64 { return 0 }
