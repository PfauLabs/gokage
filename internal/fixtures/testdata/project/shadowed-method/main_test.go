package main

import "testing"

// Total hides the method of the ledger.
func (a account) Total() int { return -1 }

func TestTotal(t *testing.T) {
	a := account{ledger{[]int{1}}}
	if a.Total() != -1 || a.Count() != 1 {
		t.Error("wrong")
	}
}
