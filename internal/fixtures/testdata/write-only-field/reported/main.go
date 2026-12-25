// Command serve answers requests.
package main

import (
	"fmt"
	"log"
	"net/http"

	"example.com/serve/internal/server"
	"example.com/serve/stats"
)

func main() {
	s := server.New("localhost:8080", 3)
	r := stats.Count(s.Name())
	log.Print(r.Lines)
	fmt.Println(s.Key("a"), s.Label())
	log.Fatal(http.ListenAndServe(s.Name(), s))
}
