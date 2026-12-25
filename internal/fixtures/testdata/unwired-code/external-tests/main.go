// Command meter counts.
package main

import (
	"fmt"

	"example.com/meter/internal/count"
)

func main() {
	var c count.Counter
	c.Add(2)
	fmt.Println(c.Value())
}
