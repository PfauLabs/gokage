// Package clock tells the time.
package clock

import "time"

// Now is used by the command.
func Now() string { return time.Now().Format(time.Kitchen) }

// Today is for others.
func Today() string { return time.Now().Format(time.DateOnly) }
