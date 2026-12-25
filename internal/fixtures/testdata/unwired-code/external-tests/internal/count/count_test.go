package count_test

import (
	"testing"

	"example.com/meter/internal/count"
)

func TestCounter(t *testing.T) {
	var c count.Counter
	c.Add(500)
	c.Reset()
	if c.Value() != 0 || c.Resets() != 1 {
		t.Error("not reset")
	}
	if count.Limit(500) != 100 || count.Peak([]int{1, 3, 2}) != 3 {
		t.Error("wrong")
	}
}
