// Package paths knows about paths.
package paths

import (
	"errors"
	"os"
	"strings"
)

// Clean makes a path short.
func Clean(path string) (string, error) {
	if path == "" {
		return "", errors.New("no path")
	}
	return trimSuffix(path, "/"), nil
}

// HasRoot tells whether a path starts at the root.
func HasRoot(path string) bool { return strings.HasPrefix(path, "/") }

// Trim cuts both ends.
func Trim(path, cut string) string { return strings.TrimLeft(trimSuffix(path, cut), cut) }

// trimSuffix is what package strings has already.
func trimSuffix(path, suffix string) string { return strings.TrimSuffix(path, suffix) }

// ReadAll reads a file.
func ReadAll(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
