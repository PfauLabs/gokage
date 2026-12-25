package shop

import (
	"mime"
	"testing"
)

// It names nothing of the package, but init has told the library about it.
func TestKind(t *testing.T) {
	if got := mime.TypeByExtension(".tea"); got != "text/tea; charset=utf-8" {
		t.Fatal(got)
	}
}
