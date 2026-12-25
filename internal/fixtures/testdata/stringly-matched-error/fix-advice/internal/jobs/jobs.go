// Package jobs keeps jobs. It cannot import package worker, which imports it.
package jobs

import (
	"errors"
	"fmt"
	"strings"
)

// ErrFull is exported.
var ErrFull = errors.New("queue is full")

var errOdd = errors.New("name has an odd length")

var names []string

// Add puts a job into the queue. It asks for a variable of its own package, and for an error
// that has none and is written in two places.
func Add(name string) error {
	err := check(name)
	if err != nil && strings.Contains(err.Error(), "an odd length") {
		return nil
	}
	if err != nil && strings.Contains(err.Error(), "is too long") {
		return nil
	}
	if len(names) > 9 {
		return ErrFull
	}
	names = append(names, name)
	return err
}

func check(name string) error {
	switch {
	case len(name)%2 == 1:
		return errOdd
	case len(name) > 80:
		return fmt.Errorf("the name %q is too long", name)
	case strings.Count(name, "/") > 9:
		return fmt.Errorf("the path %q is too long", name)
	}
	return nil
}

// Find looks for a job.
func Find(name string) error {
	for _, n := range names {
		if n == name {
			return nil
		}
	}
	return fmt.Errorf("no such job: %s", name)
}

// Long asks for an error of this package that has no variable.
func Long(name string) bool {
	err := check(name)
	return err != nil && strings.Contains(err.Error(), "is too long")
}

// Again asks for an error without a variable that package worker hands in.
func Again(err error) bool { return strings.Contains(err.Error(), "worker number") }

// Later asks for one with a variable.
func Later(err error) bool { return strings.Contains(err.Error(), "worker is asleep") }
