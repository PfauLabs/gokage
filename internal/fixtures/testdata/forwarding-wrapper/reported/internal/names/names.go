// Package names knows about names.
package names

import (
	"path/filepath"
	"strings"
)

// Name is a name.
type Name string

// Of gives the name of a path.
func Of(path string) Name { return Name(filepath.Base(path)) }

// IsHidden tells whether a file is hidden.
func IsHidden(path string) bool { return strings.HasPrefix(string(Of(path)), ".") }
