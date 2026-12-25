// Command notes shows notes.
package main

import (
	"fmt"
	"net"
	"os"
	"strings"

	"example.com/notes/internal/notes"
)

// main knows the errors of notes by their text. The one from the net package has nothing else
// to go by.
func main() {
	_, err := notes.Show("milk")
	if err != nil && strings.Contains(err.Error(), "no such note") {
		fmt.Println("nothing yet")
	}
	if err := notes.Lock("milk"); err != nil && isBusy(err) {
		fmt.Println("later")
	}
	if _, err := net.Listen("tcp", "localhost:80"); err != nil && strings.Contains(err.Error(), "permission denied") {
		os.Exit(1)
	}
}

func isBusy(err error) bool { return err.Error() == "note is busy" }
