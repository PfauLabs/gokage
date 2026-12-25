// Command logs strips dates from the lines of a log.
package main

import (
	"fmt"

	"example.com/logs/internal/lines"
)

func main() {
	fmt.Println(lines.Strip("2009/01/23 foo"), lines.Count("a\nb"))
}
