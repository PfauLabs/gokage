// Command clean has to work on its own, as other scripts do.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	fmt.Println(names(os.Args[1]))
}

func names(dir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "old.txt"))
	if err != nil {
		return nil, fmt.Errorf("read the list: %w", err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			fmt.Println("skip", line)
			continue
		}
		if name, count, ok := strings.Cut(line, "|"); ok && strings.TrimSpace(count) != "0" {
			line = strings.TrimSpace(name)
		}
		if strings.Contains(line, "?") || len(line) > 80 {
			fmt.Println("odd line", line)
		}
		if strings.Contains(line, "!") || len(line) == 1 {
			fmt.Println("strange line", line)
		}
		out = append(out, strings.ToUpper(line))
	}
	return out, nil
}
