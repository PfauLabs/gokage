package cart

import "testing"

func TestDesk(t *testing.T) {
	d := &Desk{}
	d.Serve("Ann")
	if d.Customer() != "Ann" || (&FakeBank{}).Ask() != "" {
		t.Fatal("somebody else")
	}
}
