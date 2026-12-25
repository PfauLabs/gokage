// Package view shows jobs.
package view

import "example.com/work/internal/mouse"

// Pressed is a second name for an event that does occur.
const Pressed = mouse.Press

// On tells whether an event matters.
func On(e mouse.Event) bool { return e == Pressed }
