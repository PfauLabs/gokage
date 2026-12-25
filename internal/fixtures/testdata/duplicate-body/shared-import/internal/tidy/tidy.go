// Package tidy cleans words.
package tidy

import "example.com/keys/internal/words"

// Clean does so.
func Clean(s string) string { return words.Dot(s) }
