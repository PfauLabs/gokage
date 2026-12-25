// Package meter counts.
package meter

import "log"

// Meter counts.
type Meter interface {
	Add(n int)
	// Hidden is base's own business, and each type has it from there.
	Hidden() bool
}

type base struct{ hidden bool }

func (b *base) Hidden() bool { return b.hidden }

func (b *base) show(n int) {
	if b.Hidden() {
		return
	}
	log.Print(n)
}

// Sum adds up.
type Sum struct {
	base
	n int
}

// Add adds.
func (s *Sum) Add(n int) { s.n += n; s.show(s.n) }

// Top keeps the largest.
type Top struct {
	base
	n int
}

// Add adds.
func (t *Top) Add(n int) { t.n = max(t.n, n); t.show(t.n) }

// Last keeps the last.
type Last struct {
	base
	n int
}

// Add adds.
func (l *Last) Add(n int) { l.n = n; l.show(l.n) }

// All gives one of each.
func All() []Meter { return []Meter{&Sum{}, &Top{}, &Last{base: base{hidden: true}}} }
