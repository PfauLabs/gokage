// Package hash is imported by package cache, so it cannot import cache. The function here has
// to stay, although the one in cache is exported.
package hash

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

func short(s string) string {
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

// Of makes the key of a file.
func Of(name string) string { return name + "-" + short(name) }
