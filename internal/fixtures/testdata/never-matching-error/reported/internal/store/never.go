package store

import (
	"errors"
	"io"
)

var (
	ErrGone  = errors.New("text is gone")
	ErrFull  = errors.New("store is full")
	ErrOdd   = errors.New("odd text")
	ErrEnd   = io.EOF
	ErrMoved = errors.New("text has moved")
)

type oddError struct{}

func (oddError) Error() string { return "odd" }

func (oddError) Is(target error) bool { return target == ErrOdd }

// Put stores a text.
func Put(name string) error {
	switch {
	case len(texts) > 9:
		return ErrFull
	case name == "odd":
		return oddError{}
	}
	return nil
}

// Explain finds words for an error.
func Explain(err error) string {
	switch {
	case errors.Is(err, ErrGone):
		return "gone"
	case errors.Is(err, ErrFull):
		return "full"
	case errors.Is(err, ErrOdd):
		return "odd"
	case errors.Is(err, ErrEnd):
		return "end"
	case errors.Is(err, ErrMoved):
		return "moved"
	}
	return ""
}

// Lost asks for the same error.
func Lost(err error) bool { return err == ErrGone }
