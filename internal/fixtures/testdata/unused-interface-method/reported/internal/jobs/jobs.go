// Package jobs runs jobs.
package jobs

import (
	"errors"
	"log"

	"example.com/jobs/internal/queue"
)

// Run pushes all names and does what comes out.
func Run(q queue.Queue, names []string) error {
	for _, name := range names {
		if err := q.Push(name); err != nil {
			return err
		}
	}
	for {
		job, err := q.Pop()
		if errors.Is(err, queue.ErrEmpty) {
			return nil
		}
		if err != nil {
			return err
		}
		log.Print("done: ", job)
	}
}
