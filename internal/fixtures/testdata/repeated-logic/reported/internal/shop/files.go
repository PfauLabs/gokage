// Package shop reads and changes the files of a shop.
package shop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Store is a directory with files.
type Store struct {
	Dir     string
	Skipped int
}

// Orders lists the orders.
func (s *Store) Orders() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, "orders.txt"))
	if err != nil {
		return nil, fmt.Errorf("read the list: %w", err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			s.Skipped++
			continue
		}
		if name, count, ok := strings.Cut(line, "|"); ok && strings.TrimSpace(count) != "0" {
			line = strings.TrimSpace(name)
		}
		if strings.Contains(line, "?") || len(line) > 80 {
			fmt.Println("odd line", line)
		}
		out = append(out, strings.ToUpper(line))
	}
	return out, nil
}

// Invoices lists the invoices.
func (s *Store) Invoices() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, "invoices.txt"))
	if err != nil {
		return nil, fmt.Errorf("read the list: %w", err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			s.Skipped++
			continue
		}
		if name, count, ok := strings.Cut(line, "|"); ok && strings.TrimSpace(count) != "0" {
			line = strings.TrimSpace(name)
		}
		if strings.Contains(line, "?") || len(line) > 80 {
			fmt.Println("odd line", line)
		}
		out = append(out, strings.ToUpper(line))
	}
	return out, nil
}

// Red marks a text.
func Red(text string) string {
	if os.Getenv("NO_COLOR") != "" || strings.TrimSpace(text) == "" {
		return text
	}
	var w strings.Builder
	w.WriteString("\x1b[31m")
	w.WriteString(strings.ReplaceAll(text, "\n", " "))
	w.WriteString("\x1b[0m")
	return w.String()
}

// Green marks a text.
func Green(text string) string {
	if os.Getenv("NO_COLOR") != "" || strings.TrimSpace(text) == "" {
		return text
	}
	var w strings.Builder
	w.WriteString("\x1b[32m")
	w.WriteString(strings.ReplaceAll(text, "\n", " "))
	w.WriteString("\x1b[0m")
	return w.String()
}

// Blue marks a text.
func Blue(text string) string {
	if os.Getenv("NO_COLOR") != "" || strings.TrimSpace(text) == "" {
		return text
	}
	var w strings.Builder
	w.WriteString("\x1b[34m")
	w.WriteString(strings.ReplaceAll(text, "\n", " "))
	w.WriteString("\x1b[0m")
	return w.String()
}

// Shorten cuts a text between two words.
func Shorten(text string, limit int) string {
	words := strings.Fields(text)
	for len(words) > 1 && len(strings.Join(words, " ")) > limit {
		words = words[:len(words)-1]
	}
	short := strings.Join(words, " ")
	if len(short) > limit {
		short = strings.TrimRight(short[:limit], "-.,")
	}
	if short == "" || strings.HasSuffix(short, ":") {
		return "?" + strings.TrimSuffix(short, ":")
	}
	return short
}

// Title cuts a text for the title bar.
func Title(text string) string {
	words := strings.Fields(text)
	for len(words) > 1 && len(strings.Join(words, " ")) > 40 {
		words = words[:len(words)-1]
	}
	short := strings.Join(words, " ")
	if len(short) > 40 {
		short = strings.TrimRight(short[:40], "-.,")
	}
	if short == "" || strings.HasSuffix(short, ":") {
		return "?" + strings.TrimSuffix(short, ":")
	}
	return short
}
