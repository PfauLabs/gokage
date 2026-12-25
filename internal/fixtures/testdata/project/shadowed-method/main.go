// Command bank has a test file that adds a method to a type. Inside the tests it hides the
// promoted one, but the production code still calls ledger.Total.
package main

import "fmt"

type ledger struct{ entries []int }

// Total is alive through account, which embeds the ledger.
func (l ledger) Total() int {
	sum := 0
	for _, n := range l.entries {
		sum += n
	}
	return sum
}

// Count has a test and no other user.
func (l ledger) Count() int { return len(l.entries) }

type account struct{ ledger }

func main() { fmt.Println(account{ledger{[]int{1, 2}}}.Total()) }
