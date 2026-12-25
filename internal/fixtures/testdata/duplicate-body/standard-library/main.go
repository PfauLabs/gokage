// Command letters sorts letters into trays.
package main

import (
	"fmt"
	"os"

	"example.com/letters/internal/in"
	"example.com/letters/internal/out"
)

func main() {
	fmt.Println(in.Trays(os.Args), out.Trays(os.Args))
}
