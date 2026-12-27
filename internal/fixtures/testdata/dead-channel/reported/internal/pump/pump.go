// Package pump moves things.
package pump

import (
	"fmt"
	"os"
	"time"
)

// Pump runs in a goroutine of its own.
type Pump struct {
	in          chan string
	interrupted <-chan os.Signal
	done        chan struct{}

	// stop is made and waited for. Close has forgotten it.
	stop chan struct{}

	// moved gets a value for each thing, and nobody looks.
	moved chan string

	// ready is what Run says and Move waits for.
	ready chan struct{}
}

// failures is a variable, and it is nil.
var failures chan error

// New makes a pump.
func New(interrupted <-chan os.Signal) *Pump {
	return &Pump{
		in:          make(chan string),
		interrupted: interrupted,
		done:        make(chan struct{}),
		stop:        make(chan struct{}),
		moved:       make(chan string, 8),
		ready:       make(chan struct{}),
	}
}

// Run works until it is over.
func (p *Pump) Run() {
	defer close(p.done)
	close(p.ready)
	for {
		select {
		case <-p.stop:
			return
		case <-p.interrupted:
			return
		case thing, ok := <-p.in:
			if !ok {
				return
			}
			fmt.Println(thing)
			p.moved <- thing
		case <-time.After(time.Minute):
			failures <- fmt.Errorf("nothing to do")
		}
	}
}

// Move hands something over.
func (p *Pump) Move(thing string) {
	<-p.ready
	p.in <- thing
}

// Close ends the work.
func (p *Pump) Close() { close(p.in) }

// Finished is closed at the end.
func (p *Pump) Finished() <-chan struct{} { return p.done }
