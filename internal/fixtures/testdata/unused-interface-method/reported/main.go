// Command jobs runs jobs.
package main

import (
	"log"
	"os"

	"example.com/jobs/internal/jobs"
	"example.com/jobs/internal/meter"
	"example.com/jobs/internal/queue"
	"example.com/jobs/shelf"
)

func main() {
	for _, m := range meter.All() {
		m.Add(1)
	}
	m := queue.NewMemory()
	if err := m.Clear(); err != nil { // needs no interface
		log.Fatal(err)
	}
	var q queue.Queue = m
	shelf.Fill(shelf.Wall{}, shelf.Floor{})
	if len(os.Args) > 2 {
		q = queue.Logged(queue.NewFile(os.Args[2]))
	}
	if err := jobs.Run(q, os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}
