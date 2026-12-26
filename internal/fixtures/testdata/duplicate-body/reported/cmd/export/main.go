// Command export writes the orders of a day.
package main

import (
	"fmt"
	"os"
	"strconv"

	apiv1 "example.com/export/api/v1"
	apiv2 "example.com/export/api/v2"
	"example.com/export/internal/clip"
	"example.com/export/internal/csvout"
)

func main() {
	limit := intFromEnv("EXPORT_LIMIT", 100)
	rows := [][]string{{"tea", "3"}, {"milk", "1"}}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	fmt.Print(csvout.Render(rows))
	fmt.Print(clip.Render(rows))
	fmt.Println(apiv1.Path("tea", 1), apiv2.Path("tea", 1))
}

// intFromEnv is in the other command, too. No command can import another.
func intFromEnv(name string, def int) int {
	n, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return def
	}
	if n < 0 {
		return -n
	}
	return n
}
