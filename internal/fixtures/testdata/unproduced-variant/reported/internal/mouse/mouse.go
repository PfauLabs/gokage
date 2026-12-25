// Package mouse reads the mouse.
package mouse

// Event is what the mouse did.
type Event int

// The events.
const (
	None Event = iota
	Press
	Move
)

// Read gives the next event.
func Read(button int) Event {
	if button > 0 {
		return Press
	}
	return Move
}
