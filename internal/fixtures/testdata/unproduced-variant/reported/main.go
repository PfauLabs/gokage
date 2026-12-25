// Command work does jobs.
package main

import (
	"log"
	"os"

	"example.com/work/internal/job"
	"example.com/work/internal/mouse"
	"example.com/work/internal/view"
	"example.com/work/wire"
)

func main() {
	j := job.New(os.Args[1])
	j.Run()
	log.Print(view.On(mouse.Read(len(os.Args))))
	var tagged struct {
		Name string `json:"name"`
	}
	log.Print(tagged)
	log.Print(j.Describe(), j.Color(), job.Name(job.Level(len(os.Args))), job.Parse([]byte(os.Args[1])), wire.Text(wire.Hello))
}
