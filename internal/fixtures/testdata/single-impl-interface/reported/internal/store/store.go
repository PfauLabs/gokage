// Package store keeps pictures.
package store

import "fmt"

// Storage was made for a second storage that never came.
type Storage interface {
	Put(name string, width int) error
	Has(name string) bool
}

// Disk is the only one.
type Disk struct {
	dir   string
	known map[string]int
}

var _ Storage = (*Disk)(nil)

// NewDisk stores below dir.
func NewDisk(dir string) *Disk { return &Disk{dir: dir, known: map[string]int{}} }

// Put stores a picture.
func (d *Disk) Put(name string, width int) error {
	if d.Has(name) {
		return fmt.Errorf("%s/%s exists", d.dir, name)
	}
	d.known[name] = width
	return nil
}

// Has asks for one.
func (d *Disk) Has(name string) bool { return d.known[name] > 0 }

// Clock is fine: its comment speaks of another implementation that is planned.
//
// A network time source will implement it as well.
type Clock interface{ Tick() int }

// Quartz ticks.
type Quartz struct{ ticks int }

// Tick counts.
func (q *Quartz) Tick() int {
	q.ticks++
	return q.ticks
}

// Later adds to the time.
func Later(c Clock, by int) int { return c.Tick() + by }
