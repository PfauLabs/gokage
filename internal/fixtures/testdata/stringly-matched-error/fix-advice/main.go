// Command queue shows what the advice says about each place that an error can come from.
package main

import (
	"fmt"
	"os"
	"strings"

	"example.com/queue/internal/jobs"
	"example.com/queue/internal/worker"
)

func main() {
	if err := jobs.Add(os.Args[0]); err != nil && !jobs.Long(os.Args[0]) {
		fmt.Println(describe(err))
	}
	if err := worker.Run(os.Args[0]); err != nil {
		fmt.Println(tired(err), lost(err))
	}
}

// describe asks for a variable of another package that is exported.
func describe(err error) string {
	if strings.Contains(err.Error(), "queue is full") {
		return "try later"
	}
	return "failed"
}

// tired asks for one that is not exported.
func tired(err error) bool { return strings.Contains(err.Error(), "worker is tired") }

// lost searches for a text that Run has made out of an error of package jobs.
func lost(err error) bool { return strings.Contains(err.Error(), "no such job") }
