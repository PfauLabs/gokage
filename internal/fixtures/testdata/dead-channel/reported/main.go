// Command pump moves things until it is told to stop.
package main

import (
	"os"
	"os/signal"
	"time"

	"example.com/pump/internal/pump"
)

func main() {
	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt)
	p := pump.New(interrupted)
	go p.Run()
	p.Move("a")
	time.Sleep(time.Second)
	p.Close()
	<-p.Finished()
}
