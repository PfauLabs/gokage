// Package queue holds mail that waits.
package queue

import "mailer/address"

// Queue is a list of addresses.
type Queue struct{ waiting []address.Address }

// New makes an empty queue.
func New() *Queue { return &Queue{} }

// Add puts an address at the end.
func (q *Queue) Add(a address.Address) { q.waiting = append(q.waiting, a) }

// Len counts the addresses.
func (q *Queue) Len() int { return len(q.waiting) }
