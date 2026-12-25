// Package worker does the jobs.
package worker

import (
	"errors"
	"fmt"

	"example.com/queue/internal/jobs"
)

var errTired = errors.New("worker is tired")

// ErrAsleep is exported, but package jobs cannot import this one.
var ErrAsleep = errors.New("worker is asleep")

// Run does a job.
func Run(name string) error {
	if err := jobs.Find(name); err != nil {
		return fmt.Errorf("run: %v", err)
	}
	if err := start(len(name)); err != nil && (jobs.Again(err) || jobs.Later(err)) {
		return errTired
	}
	return nil
}

func start(n int) error {
	switch n {
	case 0:
		return fmt.Errorf("worker number %d is missing", n)
	case 1:
		return ErrAsleep
	}
	return nil
}
