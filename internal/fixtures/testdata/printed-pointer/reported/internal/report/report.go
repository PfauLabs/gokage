// Package report prints zones. Their fields are pointers, because a setting may be missing.
package report

import (
	"fmt"
	"os"
)

// Zone has settings that may be missing.
type Zone struct {
	Name  *string
	Port  *int
	Level *Level
	Owner *Owner
}

// Level says itself how it is printed, also behind a pointer.
type Level int

func (l Level) String() string { return [...]string{"low", "high"}[l] }

// Owner is a struct, which fmt prints as &{...}.
type Owner struct{ ID int }

// Check forgets that Name is a pointer.
func (z *Zone) Check() error {
	if z.Port == nil {
		return fmt.Errorf("zone %v has no port", z.Name)
	}
	return nil
}

// Show prints the port through logf, which hands it on to fmt. The others come out as they
// should: Level and Owner, the value behind Name, and an address that somebody asks for.
func (z *Zone) Show() {
	logf("port %d", z.Port)
	logf("level %v, owner %v, name %s", z.Level, z.Owner, *z.Name)
	logf("name is at %p", z.Name)
	var n int
	if _, err := fmt.Sscan("7", &n); err == nil {
		logf("%d", n)
	}
	count(z.Name, z.Port)
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
}

// count does not print what it gets.
func count(args ...any) { logf("%d", len(args)) }
