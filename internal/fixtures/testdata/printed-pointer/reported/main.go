// Command zones shows the settings of a zone.
package main

import (
	"fmt"
	"os"

	"example.com/zones/internal/report"
)

func main() {
	name, port := "west", 8080
	z := report.Zone{Name: &name, Port: &port}
	if err := z.Check(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	z.Show()
}
