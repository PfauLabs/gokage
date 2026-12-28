package store

import "testing"

func TestExplain(t *testing.T) {
	if Explain(ErrMoved) != "moved" {
		t.Fatal("not moved")
	}
}
