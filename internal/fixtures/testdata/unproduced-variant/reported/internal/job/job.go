// Package job runs jobs.
package job

import (
	"encoding/json"
	"log"
)

// State is where a job stands.
type State int

// The states.
const (
	Waiting State = iota // the zero value needs nobody to set it
	Running
	Paused // nobody pauses a job
	Done
	Lost // nobody asks for it either, so it is dead code and no business of this rule
)

// Level comes from a number.
type Level int

// The levels.
const (
	Low Level = iota + 1
	High
)

// Mode comes from a file.
type Mode string

// The modes.
const (
	Fast   Mode = "fast"
	Gentle Mode = "gentle"
)

// Color is always made by the code around this package, which has no names for it.
type Color string

// The colors.
const (
	Red  Color = "red"
	Blue Color = "blue"
)

// Config is a file.
type Config struct{ Mode Mode }

// Job is one job.
type Job struct {
	name  string
	state State
	color Color
}

// New makes a job.
func New(name string) *Job { return &Job{name: name, color: ""} }

// Run runs it.
func (j *Job) Run() {
	j.state = Running
	log.Print(j.name)
	j.state = Done
}

// Describe says where the job stands.
func (j *Job) Describe() string {
	switch j.state {
	case Waiting:
		return "waiting"
	case Running:
		return "running"
	case Paused:
		return "paused"
	case Done:
		return "done"
	}
	return "?"
}

// Color compares.
func (j *Job) Color() string {
	if j.color == Red || j.color == Blue {
		return "bright"
	}
	return "dark"
}

// Name names a level.
func Name(l Level) string {
	if l == High {
		return "high"
	}
	if l < Low {
		return Name(Low)
	}
	return "low"
}

// Parse reads a file.
func Parse(data []byte) bool {
	c := Config{Mode: Fast}
	if err := json.Unmarshal(data, &c); err != nil {
		return false
	}
	return c.Mode == Gentle
}
