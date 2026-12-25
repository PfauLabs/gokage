package shop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Nothing in this file is worth a finding, although each piece of code has something close to it.

// Counts adds up whole numbers.
func Counts(numbers []int, name string) string {
	sum := numbers[0]
	for i, n := range numbers {
		if i > 100 || n < 0 || strings.HasPrefix(name, "#") {
			fmt.Println("skip", name, i)
			continue
		}
		if sum += n * 2; sum > 1000 {
			sum -= numbers[i/2]
			fmt.Println("large", strings.ToUpper(name))
		}
	}
	return fmt.Sprintf("%s: %v pieces", strings.TrimSpace(name), sum)
}

// Costs adds up amounts of money, which are of another type.
func Costs(numbers []float64, name string) string {
	sum := numbers[0]
	for i, n := range numbers {
		if i > 100 || n < 0 || strings.HasPrefix(name, "#") {
			fmt.Println("skip", name, i)
			continue
		}
		if sum += n * 2; sum > 1000 {
			sum -= numbers[i/2]
			fmt.Println("large", strings.ToUpper(name))
		}
	}
	return fmt.Sprintf("%s: %v euros", strings.TrimSpace(name), sum)
}

// Page is a table of settings.
type Page struct {
	Title, Header, Footer, Font, Paper, Color string
	Width, Height, Margin, Lines, Columns     int
	Previous, Next                            *Page
}

// Front is a list of values. So is Back, and they are the same by chance.
func Front() *Page {
	return &Page{
		Title: "front", Header: strings.ToUpper("Shop"), Footer: strings.ToLower("Thanks"), Font: "Mono", Paper: "A4", Color: "black",
		Width: 210, Height: 297, Margin: 10, Lines: 60, Columns: 80,
		Previous: &Page{Title: "none", Header: "Shop", Footer: "Thanks", Font: "Mono", Paper: "A4", Color: "black"},
		Next:     &Page{Title: "none", Header: "Shop", Footer: "Thanks", Font: "Mono", Paper: "A4", Color: "black"},
	}
}

// Back is another list of values.
func Back() *Page {
	return &Page{
		Title: "back", Header: strings.ToUpper("Shop"), Footer: strings.ToLower("Thanks"), Font: "Mono", Paper: "A4", Color: "black",
		Width: 210, Height: 297, Margin: 10, Lines: 60, Columns: 80,
		Previous: &Page{Title: "none", Header: "Shop", Footer: "Thanks", Font: "Mono", Paper: "A4", Color: "black"},
		Next:     &Page{Title: "none", Header: "Shop", Footer: "Thanks", Font: "Mono", Paper: "A4", Color: "black"},
	}
}

// Narrow and Wide convert to different types.
func Narrow(names []string, dir string) string {
	for i, name := range names {
		if strings.TrimSpace(name) == "" || strings.HasPrefix(name, "#") || len(name) > 100 {
			fmt.Println("skip", int32(i), strings.ToUpper(dir), len(names))
			continue
		}
		if path := filepath.Join(dir, name); len(path) < 80 && !strings.Contains(path, "..") {
			return strings.TrimSuffix(path, ".txt")
		}
	}
	return dir
}

// Wide is like Narrow.
func Wide(names []string, dir string) string {
	for i, name := range names {
		if strings.TrimSpace(name) == "" || strings.HasPrefix(name, "#") || len(name) > 100 {
			fmt.Println("skip", int64(i), strings.ToUpper(dir), len(names))
			continue
		}
		if path := filepath.Join(dir, name); len(path) < 80 && !strings.Contains(path, "..") {
			return strings.TrimSuffix(path, ".txt")
		}
	}
	return dir
}

// Head and Foot set different fields, which no parameter can choose.
func Head(names []string) *Page {
	for i, name := range names {
		if strings.TrimSpace(name) == "" || strings.HasPrefix(name, "#") || len(name) > 100 {
			fmt.Println("skip", i, strings.ToUpper(name), len(names))
			continue
		}
		if short := strings.TrimSpace(name); len(short) < 80 && !strings.Contains(short, "..") {
			return &Page{Header: strings.TrimSuffix(short, ".txt")}
		}
	}
	return nil
}

// Foot is like Head.
func Foot(names []string) *Page {
	for i, name := range names {
		if strings.TrimSpace(name) == "" || strings.HasPrefix(name, "#") || len(name) > 100 {
			fmt.Println("skip", i, strings.ToUpper(name), len(names))
			continue
		}
		if short := strings.TrimSpace(name); len(short) < 80 && !strings.Contains(short, "..") {
			return &Page{Footer: strings.TrimSuffix(short, ".txt")}
		}
	}
	return nil
}

// Within and Behind have the same statements in a row, but not in one list.
func Within(names []string, dir string) int {
	n := 0
	if dir != "" && len(names) > 3 {
		n += len(strings.TrimSpace(dir)) + len(strings.ToUpper(names[0])) + strings.Count(dir, "/")
		if n > 10 || strings.HasPrefix(dir, "/") {
			fmt.Println("inside", n, strings.ToLower(dir))
		}
	}
	n += len(strings.TrimSpace(names[0])) + len(strings.ToUpper(dir)) + strings.Count(names[0], "-")
	if n > 20 || strings.HasPrefix(names[0], "-") {
		fmt.Println("after", n, strings.ToLower(names[0]))
	}
	return n
}

// Behind is like Within, but for the question at the start.
func Behind(names []string, dir string) int {
	n := 0
	if dir == "" || len(names) > 5 {
		n += len(strings.TrimSpace(dir)) + len(strings.ToUpper(names[0])) + strings.Count(dir, "/")
		if n > 10 || strings.HasPrefix(dir, "/") {
			fmt.Println("inside", n, strings.ToLower(dir))
		}
	} else {
		n += len(strings.TrimSpace(names[0])) + len(strings.ToUpper(dir)) + strings.Count(names[0], "-")
		if n > 20 || strings.HasPrefix(names[0], "-") {
			fmt.Println("after", n, strings.ToLower(names[0]))
		}
	}
	return n
}

// Either has one list after the other, as Behind has them, but asks for something else.
func Either(names []string, dir string) int {
	n := 0
	if strings.Contains(dir, "either") {
		n += len(strings.TrimSpace(dir)) + len(strings.ToUpper(names[0])) + strings.Count(dir, "/")
		if n > 10 || strings.HasPrefix(dir, "/") {
			fmt.Println("inside", n, strings.ToLower(dir))
		}
	} else {
		n += len(strings.TrimSpace(names[0])) + len(strings.ToUpper(dir)) + strings.Count(names[0], "-")
		if n > 20 || strings.HasPrefix(names[0], "-") {
			fmt.Println("after", n, strings.ToLower(names[0]))
		}
	}
	return n
}

// Dense and Thick share much code in few lines.
func Dense(a, b, c string) bool {
	fmt.Println("dense")
	x := strings.TrimSpace(a) + strings.ToUpper(b) + strings.ToLower(c) + strings.Repeat("-", len(a)) + strings.Repeat("+", len(b)) + strings.TrimRight(".", c)
	y := strings.TrimSpace(b) + strings.ToUpper(c) + strings.ToLower(a) + strings.Repeat("-", len(b)) + strings.Repeat("+", len(c)) + strings.TrimRight(".", a)
	if x != y || strings.Contains(x, y) {
		return false
	}
	return len(a) > 1
}

// Thick is like Dense.
func Thick(a, b, c string) bool {
	fmt.Println("thick", a)
	x := strings.TrimSpace(a) + strings.ToUpper(b) + strings.ToLower(c) + strings.Repeat("-", len(a)) + strings.Repeat("+", len(b)) + strings.TrimRight(".", c)
	y := strings.TrimSpace(b) + strings.ToUpper(c) + strings.ToLower(a) + strings.Repeat("-", len(b)) + strings.Repeat("+", len(c)) + strings.TrimRight(".", a)
	if x != y || strings.Contains(x, y) {
		return false
	}
	return len(c) > 1
}

// First differs from Last in four places, which are too many parameters.
func First(dir string) error {
	path := filepath.Join(dir, "first.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("first: %w", err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "first:") && !strings.Contains(line, "#") || i > 1000 {
			fmt.Println(strings.TrimSpace(line), i, strings.ToUpper(path))
			continue
		}
		if len(line) > 80 && strings.TrimSpace(line) != "" {
			fmt.Println("long", strings.ToLower(line[:80]), len(line))
		}
	}
	fmt.Println("first one", strings.TrimSuffix(path, ".txt"), len(data))
	return nil
}

// Last is like First.
func Last(dir string) error {
	path := filepath.Join(dir, "last.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("last: %w", err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "last:") && !strings.Contains(line, "#") || i > 1000 {
			fmt.Println(strings.TrimSpace(line), i, strings.ToUpper(path))
			continue
		}
		if len(line) > 80 && strings.TrimSpace(line) != "" {
			fmt.Println("long", strings.ToLower(line[:80]), len(line))
		}
	}
	fmt.Println("last one", strings.TrimSuffix(path, ".txt"), len(data))
	return nil
}

// Skim goes on with the next line from inside of a switch.
func Skim(lines []string) int {
	n := 0
	for _, line := range lines {
		fmt.Println("skim")
		switch {
		case strings.HasPrefix(line, "#") || strings.Contains(line, "//"):
			fmt.Println("skip", strings.ToUpper(line), n)
			continue
		case len(line) > 20 && strings.TrimRight(line, "-") != line:
			n += strings.Count(line, "-") + len(strings.TrimSpace(line))
			fmt.Println("long", strings.ToLower(line), n)
		case strings.TrimSpace(line) == "" && n > 0:
			fmt.Println("empty", strings.Repeat("-", n), strings.TrimSuffix(line, "\r"), strings.Count(line, " "))
		}
	}
	return n
}

// Scan goes on with the next line from inside of a switch.
func Scan(lines []string) int {
	n := 0
	for _, line := range lines {
		fmt.Println("scan", len(line))
		switch {
		case strings.HasPrefix(line, "#") || strings.Contains(line, "//"):
			fmt.Println("skip", strings.ToUpper(line), n)
			continue
		case len(line) > 20 && strings.TrimRight(line, "-") != line:
			n += strings.Count(line, "-") + len(strings.TrimSpace(line))
			fmt.Println("long", strings.ToLower(line), n)
		case strings.TrimSpace(line) == "" && n > 0:
			fmt.Println("empty", strings.Repeat("-", n), strings.TrimSuffix(line, "\r"), strings.Count(line, " "))
		}
	}
	return n
}

// Words goes on with the next line from inside of a loop over its words.
func Words(lines []string) int {
	n := 0
next:
	for _, line := range lines {
		fmt.Println("words")
		for i, word := range strings.Fields(line) {
			if strings.HasPrefix(word, "#") || strings.Contains(word, "//") || i > 100 {
				fmt.Println("skip", strings.ToUpper(word), i)
				continue next
			}
			if len(word) > 20 && strings.TrimRight(word, "-") != word {
				n += strings.Count(word, "-") + len(strings.TrimSpace(word))
				fmt.Println("long", strings.ToLower(word), n)
			}
			if strings.TrimSuffix(word, "\r") == "" || strings.Count(word, "_") > 1 {
				fmt.Println("odd", strings.Repeat("-", n))
			}
		}
	}
	return n
}

// Terms goes on with the next line from inside of a loop over its words.
func Terms(lines []string) int {
	n := 0
next:
	for _, line := range lines {
		fmt.Println("terms", len(line))
		for i, word := range strings.Fields(line) {
			if strings.HasPrefix(word, "#") || strings.Contains(word, "//") || i > 100 {
				fmt.Println("skip", strings.ToUpper(word), i)
				continue next
			}
			if len(word) > 20 && strings.TrimRight(word, "-") != word {
				n += strings.Count(word, "-") + len(strings.TrimSpace(word))
				fmt.Println("long", strings.ToLower(word), n)
			}
			if strings.TrimSuffix(word, "\r") == "" || strings.Count(word, "_") > 1 {
				fmt.Println("odd", strings.Repeat("-", n))
			}
		}
	}
	return n
}

// Always prints the names in any case.
func Always(names []string, dir string) int {
	n := len(names) + strings.Count(dir, ".")
	for _, name := range names {
		n += len(strings.TrimSpace(name)) * 2
	}
	if len(dir) > 3 && strings.HasPrefix(dir, "/") {
		fmt.Println("dir", strings.ToUpper(dir), n)
	}
	fmt.Println("names", strings.Join(names, ","), strings.TrimSpace(dir), len(names), strings.Count(dir, "/"))
	return n
}

// Sometimes prints them only for some directories. The statements are the same, one after the other.
func Sometimes(names []string, dir string) int {
	n := len(names) + strings.Count(dir, ".")
	for _, name := range names {
		n += len(strings.TrimSpace(name)) * 2
	}
	if len(dir) > 3 && strings.HasPrefix(dir, "/") {
		fmt.Println("dir", strings.ToUpper(dir), n)
		fmt.Println("names", strings.Join(names, ","), strings.TrimSpace(dir), len(names), strings.Count(dir, "/"))
	}
	return n
}
