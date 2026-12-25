package main

import "testing"

type recorder struct{ lines []string }

func (r *recorder) Print(text string) { r.lines = append(r.lines, text) }

func TestLogger(t *testing.T) {
	r := &recorder{}
	var l logger = r
	l.Print("a")
	if size(words(r.lines)) != 1 {
		t.Fatal(r.lines)
	}
}
