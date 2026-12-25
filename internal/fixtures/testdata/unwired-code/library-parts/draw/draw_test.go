package draw

import (
	"testing"

	"example.com/shapes/fake"
	"example.com/shapes/shape"
)

func TestLine(t *testing.T) {
	c := shape.Circle{Radius: fake.Radius()}
	if got := Line(c.Area()); len(got) != 12 {
		t.Errorf("got %q", got)
	}
}
