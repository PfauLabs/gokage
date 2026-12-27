package shop

import (
	"errors"
	"io"
	"log"
	"os"
)

// Print and Send have the same end, and all of it is what they do with their error.
func Print(name string) {
	_, err := os.Stat(name)
	if err != nil {
		log.Println("failed", err.Error(), len(err.Error()), cap([]byte(err.Error())))
		log.Println("missing", errors.Is(err, os.ErrNotExist), errors.Is(err, os.ErrExist))
		log.Println("closed", errors.Is(err, os.ErrClosed), errors.Is(err, io.ErrClosedPipe))
		log.Println("ended", errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF))
		log.Println("denied", errors.Is(err, os.ErrPermission), errors.Is(err, os.ErrInvalid))
	}
}

// Send does it after something else.
func Send(from, to string) {
	log.Println(from, to)
	err := os.Rename(from, to)
	if err != nil {
		log.Println("failed", err.Error(), len(err.Error()), cap([]byte(err.Error())))
		log.Println("missing", errors.Is(err, os.ErrNotExist), errors.Is(err, os.ErrExist))
		log.Println("closed", errors.Is(err, os.ErrClosed), errors.Is(err, io.ErrClosedPipe))
		log.Println("ended", errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF))
		log.Println("denied", errors.Is(err, os.ErrPermission), errors.Is(err, os.ErrInvalid))
	}
}
