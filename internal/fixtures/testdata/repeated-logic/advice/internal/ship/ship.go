// Package ship sends things.
package ship

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
)

// Title cuts a text after forty letters.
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

// Count and Weigh share lines that return from inside of a loop.
func Count(text string) int {
	fmt.Println("count")
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			return 0
		}
		total += len(strings.TrimSpace(line)) + i
		if name, _, ok := strings.Cut(line, ":"); ok {
			total -= len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "box") {
		fmt.Println("large", total, strings.ToUpper(lines[0]))
	}
	return total
}

// Weigh is another one.
func Weigh(text string) int {
	fmt.Println("weigh", len(text))
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			return 0
		}
		total += len(strings.TrimSpace(line)) + i
		if name, _, ok := strings.Cut(line, ":"); ok {
			total -= len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "box") {
		fmt.Println("large", total, strings.ToUpper(lines[0]))
	}
	return total * 2
}

// Walk shares lines with Climb. The function inside of them returns, and they do not.
func Walk(text string) int {
	fmt.Println("walk")
	n := 0
	each := func(line string) bool {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			return false
		}
		n += len(strings.TrimSpace(line)) + strings.Count(line, "/")
		return n < 100 || strings.Contains(text, line)
	}
	for _, line := range strings.Split(strings.ToLower(text), "\n") {
		if !each(line) && len(line) > 3 {
			fmt.Println("stop", strings.ToUpper(line), n)
		}
	}
	if n > 1000 {
		fmt.Println("high", n, len(text))
	}
	if n < 0 {
		fmt.Println("low", n, len(text))
	}
	return n
}

// Climb is another one.
func Climb(text string) int {
	fmt.Println("climb", len(text))
	n := 0
	each := func(line string) bool {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			return false
		}
		n += len(strings.TrimSpace(line)) + strings.Count(line, "/")
		return n < 100 || strings.Contains(text, line)
	}
	for _, line := range strings.Split(strings.ToLower(text), "\n") {
		if !each(line) && len(line) > 3 {
			fmt.Println("stop", strings.ToUpper(line), n)
		}
	}
	if n > 1000 {
		fmt.Println("high", n, len(text))
	}
	if n < 0 {
		fmt.Println("low", n, len(text))
	}
	return n * 3
}

// Read and Load begin to be the same with the question about the error, which stays where it is.
func Read(name string) (string, error) {
	data, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	text := string(data)
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		total += len(strings.TrimSpace(line)) + i
		if name, _, ok := strings.Cut(line, ":"); ok {
			total -= len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "ship") {
		fmt.Println("large", total, strings.ToUpper(lines[0]))
	}
	return text, nil
}

// Load gets the data in another way.
func Load(name string) (string, error) {
	data, err := os.ReadFile(os.Getenv("HOME") + name)
	if err != nil {
		return "", err
	}
	text := string(data)
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		total += len(strings.TrimSpace(line)) + i
		if name, _, ok := strings.Cut(line, ":"); ok {
			total -= len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "ship") {
		fmt.Println("large", total, strings.ToUpper(lines[0]))
	}
	return text + "!", nil
}

// Save and Keep begin with a question about more than the error, which goes along.
func Save(name, text string) error {
	err := os.WriteFile(name, []byte(text), 0o600)
	if err != nil && len(text) > 3 {
		fmt.Println("save", strings.ToUpper(name))
	}
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		total += len(strings.TrimSpace(line)) + i
		if name, _, ok := strings.Cut(line, ":"); ok {
			total -= len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "box") {
		fmt.Println("many", total, strings.ToLower(lines[0]))
	}
	return err
}

// Keep writes to another place.
func Keep(name, text string) error {
	err := os.WriteFile(os.Getenv("HOME")+name, []byte(text), 0o600)
	if err != nil && len(text) > 3 {
		fmt.Println("save", strings.ToUpper(name))
	}
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		total += len(strings.TrimSpace(line)) + i
		if name, _, ok := strings.Cut(line, ":"); ok {
			total -= len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "box") {
		fmt.Println("many", total, strings.ToLower(lines[0]))
	}
	return errors.Join(err, nil)
}

// Lock and Hold prepare the last part with a mutex, which stays out of the shared lines.
func (d *Dock) Lock(text string) int {
	fmt.Println("lock")
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasSuffix(line, "#") {
			continue
		}
		total -= len(strings.TrimSpace(line)) * i
		if name, _, ok := strings.Cut(line, "="); ok {
			total += len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "dock") {
		fmt.Println("large", total, strings.ToUpper(lines[0]))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.count += total
	return d.count
}

// Hold does the same before something else.
func (d *Dock) Hold(text string) int {
	fmt.Println("hold", len(text))
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasSuffix(line, "#") {
			continue
		}
		total -= len(strings.TrimSpace(line)) * i
		if name, _, ok := strings.Cut(line, "="); ok {
			total += len(strings.TrimSpace(name))
		}
	}
	if total > 100 && len(lines) > 3 || strings.Contains(text, "dock") {
		fmt.Println("large", total, strings.ToUpper(lines[0]))
	}
	d.mu.Lock()
	d.count = max(d.count, total)
	d.mu.Unlock()
	return total
}

// Dock counts.
type Dock struct {
	mu    sync.Mutex
	count int
}
