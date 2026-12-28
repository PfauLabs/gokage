package notes

import (
	"fmt"
	"os"

	"example.com/notes/internal/store"
)

// Open wraps what it gets.
func Open(name string) ([]byte, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	return data, nil
}

// Peek does so only for a name.
func Peek(name string) ([]byte, error) {
	data, err := os.ReadFile(name)
	if err != nil && name != "" {
		return nil, fmt.Errorf("peek %s: %w", name, err)
	}
	return data, err
}

// Take gives a type of its own.
func Take(name string) error {
	if err := store.Hold(name); err != nil {
		return fmt.Errorf("take: %w", err)
	}
	return nil
}
