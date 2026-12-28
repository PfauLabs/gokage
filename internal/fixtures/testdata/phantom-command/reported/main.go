// Command ferry takes files from one place to another.
package main

import (
	"flag"
	"fmt"

	"example.com/ferry/quay"
)

func main() {
	from := flag.String("from", ".", "where the files are")
	flag.Parse()
	fmt.Println(*from, quay.Berths)
}
