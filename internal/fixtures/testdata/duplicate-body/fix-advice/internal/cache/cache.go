// Package cache stores results.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"example.com/build/internal/cache/internal/disk"
	"example.com/build/internal/hash"
)

// Short does what hash.short does.
func Short(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "empty"
	}
	sum := sha256.Sum256([]byte(s))
	if s == "all" {
		return "every"
	}
	return hex.EncodeToString(sum[:6])
}

// Name is where a result lives.
func Name(s string) string { return disk.Clean(hash.Of(s) + Short(s)) }

// CleanPath and cleanName are the same. The exported one stays, although its name is longer or
// comes later.
func CleanPath(s string) string {
	return strings.Trim(strings.ReplaceAll(strings.ToLower(s), "\\", "/"), "/.") + "/"
}

func clean(s string) string {
	return strings.Trim(strings.ReplaceAll(strings.ToLower(s), "\\", "/"), "/.") + "/"
}

// Local keeps results on disk.
type Local struct{ dir string }

// Remote keeps them on a server.
type Remote struct{ url string }

// Check is the same for both, and neither type can call the other.
func (Local) Check(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("no name")
	case len(name) > 255:
		return errors.New("the name is too long")
	case strings.HasPrefix(name, "."):
		return errors.New("the name starts with a dot")
	}
	return nil
}

func (Remote) Check(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("no name")
	case len(name) > 255:
		return errors.New("the name is too long")
	case strings.HasPrefix(name, "."):
		return errors.New("the name starts with a dot")
	}
	return nil
}

// Known is also a function, known, which can be called from anywhere.
func (Local) Known(kind string) bool {
	switch kind {
	case "object", "archive", "test", "vet", "link", "cover", "fuzz", "doc", "generate":
		return true
	case "":
		return false
	}
	return strings.HasPrefix(kind, "x-") || strings.HasSuffix(kind, "-x") || strings.Contains(kind, "/") || len(kind) == 1
}

func known(kind string) bool {
	switch kind {
	case "object", "archive", "test", "vet", "link", "cover", "fuzz", "doc", "generate":
		return true
	case "":
		return false
	}
	return strings.HasPrefix(kind, "x-") || strings.HasSuffix(kind, "-x") || strings.Contains(kind, "/") || len(kind) == 1
}

// All uses everything.
func All(name string) string {
	l, r := Local{}, Remote{}
	if l.Check(name) != nil || r.Check(name) != nil || !l.Known(name) || !known(name) {
		return ""
	}
	return l.dir + r.url + CleanPath(name) + clean(name)
}
