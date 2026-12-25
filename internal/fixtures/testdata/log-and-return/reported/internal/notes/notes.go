// Package notes reads notes from files.
package notes

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
)

// Read logs both of its errors and returns them.
func Read(name string) (string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		slog.Error("read", "name", name, "err", err)
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	if err := parse(data); err != nil {
		slog.Warn("parse", "err", err)
		return "", err
	}
	return string(data), nil
}

func parse(data []byte) error {
	if len(data) == 0 {
		return errors.New("empty note")
	}
	return nil
}

// List leaves the logging to its caller.
func List(dir string) error {
	if _, err := os.ReadDir(dir); err != nil {
		return fmt.Errorf("list: %w", err)
	}
	return nil
}

// Quiet logs its error, and nobody does so again.
func Quiet() error {
	if err := os.Chdir("notes"); err != nil {
		slog.Error("chdir", "err", err)
		return err
	}
	return nil
}
