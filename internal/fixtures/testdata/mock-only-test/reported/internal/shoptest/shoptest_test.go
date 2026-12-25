package shoptest

import "testing"

// The kit for tests has tests too.
func TestPrice(t *testing.T) {
	if Price() != 9 {
		t.Fatal(Price())
	}
}
