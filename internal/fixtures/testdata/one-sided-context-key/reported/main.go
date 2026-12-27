// Command desk answers requests.
package main

import (
	"net/http"
	"os"

	"example.com/desk/internal/desk"
)

func main() {
	http.Handle("/", desk.Note(http.HandlerFunc(desk.Answer)))
	if err := http.ListenAndServe(":8080", nil); err != nil {
		os.Exit(1)
	}
}
