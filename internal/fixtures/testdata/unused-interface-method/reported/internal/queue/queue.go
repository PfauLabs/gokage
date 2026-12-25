// Package queue holds queues of jobs.
package queue

import (
	"errors"
	"log"
	"os"
	"strings"
)

// Queue is where jobs wait.
type Queue interface {
	Push(job string) error
	Pop() (string, error)
	// Clear is called by nobody.
	Clear() error
	// Peek is called only by Logged, which has it because of the interface.
	Peek() (string, bool)
	Close() error
	isQueue()
	// IsSafe tells queues from other types: most only say yes.
	IsSafe() bool
}

// ErrEmpty says that nothing waits.
var ErrEmpty = errors.New("no jobs")

// Memory is a queue that forgets.
type Memory struct{ jobs []string }

// NewMemory makes one.
func NewMemory() *Memory { return &Memory{} }

func (m *Memory) isQueue() {}

// IsSafe says yes.
func (m *Memory) IsSafe() bool { return true }

// Push adds a job.
func (m *Memory) Push(job string) error {
	m.jobs = append(m.jobs, job)
	return nil
}

// Pop takes a job.
func (m *Memory) Pop() (string, error) {
	if len(m.jobs) == 0 {
		return "", ErrEmpty
	}
	job := m.jobs[0]
	m.jobs = m.jobs[1:]
	return job, nil
}

// Clear forgets all jobs.
func (m *Memory) Clear() error {
	m.jobs = nil
	return nil
}

// Peek shows a job.
func (m *Memory) Peek() (string, bool) {
	if len(m.jobs) == 0 {
		return "", false
	}
	return m.jobs[0], true
}

// Close does nothing.
func (m *Memory) Close() error { return nil }

// File is a queue in a file.
type File struct{ name string }

// NewFile uses the file.
func NewFile(name string) *File { return &File{name: name} }

func (f *File) isQueue() {}

// IsSafe says yes.
func (f *File) IsSafe() bool { return true }

func (f *File) read() ([]string, error) {
	data, err := os.ReadFile(f.name)
	return strings.Fields(string(data)), err
}

func (f *File) write(jobs []string) error {
	return os.WriteFile(f.name, []byte(strings.Join(jobs, "\n")), 0o600)
}

// Push adds a job.
func (f *File) Push(job string) error {
	jobs, err := f.read()
	if err != nil {
		return err
	}
	return f.write(append(jobs, job))
}

// Pop takes a job.
func (f *File) Pop() (string, error) {
	jobs, err := f.read()
	if err != nil {
		return "", err
	}
	if len(jobs) == 0 {
		return "", ErrEmpty
	}
	return jobs[0], f.write(jobs[1:])
}

// Clear deletes the file.
func (f *File) Clear() error { return os.Remove(f.name) }

// Peek shows a job.
func (f *File) Peek() (string, bool) {
	jobs, err := f.read()
	if err != nil || len(jobs) == 0 {
		return "", false
	}
	return jobs[0], true
}

// Close checks that the file is still there.
func (f *File) Close() error {
	_, err := os.Stat(f.name)
	return err
}

type logged struct{ inner Queue }

// Logged logs each call.
func Logged(q Queue) Queue { return &logged{q} }

func (l *logged) isQueue() {}

// IsSafe asks.
func (l *logged) IsSafe() bool { return l.inner != nil }

func (l *logged) Push(job string) error {
	log.Print("push ", job)
	return l.inner.Push(job)
}

func (l *logged) Pop() (string, error) {
	log.Print("pop")
	return l.inner.Pop()
}

func (l *logged) Clear() error {
	log.Print("clear")
	return l.inner.Clear()
}

func (l *logged) Peek() (string, bool) {
	log.Print("peek")
	return l.inner.Peek()
}

func (l *logged) Close() error {
	log.Print("close")
	return l.inner.Close()
}
