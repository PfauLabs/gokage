package config

import (
	"fmt"
	"path"
	"strings"
)

// Globs are patterns for slash paths below the root. `*`, `?` and `[a-z]` match within one part
// of the path, `**` matches any number of parts.
type Globs []string

func parseGlobs(patterns []string) (Globs, error) {
	globs := make(Globs, len(patterns))
	for i, pattern := range patterns {
		if strings.Contains(pattern, `\`) {
			return nil, fmt.Errorf("pattern `%s`: separate directories with `/`", pattern)
		}
		if _, err := path.Match(pattern, ""); err != nil {
			return nil, fmt.Errorf("pattern `%s`: %w", pattern, err)
		}
		globs[i] = strings.Trim(path.Clean(pattern), "/")
	}
	return globs, nil
}

// Match tells whether a pattern matches the path or a directory above it.
func (g Globs) Match(file string) bool {
	parts := strings.Split(file, "/")
	for _, pattern := range g {
		pattern := strings.Split(pattern, "/")
		for end := range parts {
			if matchParts(pattern, parts[:end+1]) {
				return true
			}
		}
	}
	return false
}

// matchParts goes back only to the last `**`: whatever an earlier one could take, the last one
// can take too. That keeps many of them from multiplying the time.
func matchParts(pattern, parts []string) bool {
	var retryPattern, retryParts []string
	for len(pattern) > 0 || len(parts) > 0 {
		if len(pattern) > 0 && pattern[0] == "**" {
			pattern = pattern[1:]
			retryPattern, retryParts = pattern, parts
			continue
		}
		if len(pattern) > 0 && len(parts) > 0 {
			if ok, err := path.Match(pattern[0], parts[0]); ok && err == nil {
				pattern, parts = pattern[1:], parts[1:]
				continue
			}
		}
		if len(retryParts) == 0 {
			return false
		}
		retryParts = retryParts[1:]
		pattern, parts = retryPattern, retryParts
	}
	return true
}
