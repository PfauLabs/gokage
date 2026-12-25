// Package e2e tests the program from the outside.
package e2e

import (
	"mime"
	"testing"

	_ "example.com/shop/internal/shop"
)

// The import makes the package tell the library about itself.
func TestKindFromOutside(t *testing.T) {
	if got := mime.TypeByExtension(".tea"); got != "text/tea; charset=utf-8" {
		t.Fatal(got)
	}
}
