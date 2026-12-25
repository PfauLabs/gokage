package main

import "testing"

func TestCSV(t *testing.T) {
	if got := csvTable([][]string{{"a"}}); got != "\"a\",\n" {
		t.Error(got)
	}
	if csvTable(nil) != "" {
		t.Error("not empty")
	}
}

func TestEscape(t *testing.T) {
	if escape("a") != `"a"` {
		t.Fail()
	}
}
