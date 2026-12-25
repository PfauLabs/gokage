package cart

import "testing"

func TestRemove(t *testing.T) {
	c := New()
	c.Add("tea", 1)
	c.Remove("tea")
	if Size(c) != 0 {
		t.Fatal("tea is still there")
	}
}
