// Package ring is for others.
package ring

// Ring is a buffer.
type Ring struct{ items []int }

// Push adds an item.
func (r *Ring) Push(n int) { r.items = append(r.items, n) }

func (r *Ring) drop() { r.items = r.items[1:] }
