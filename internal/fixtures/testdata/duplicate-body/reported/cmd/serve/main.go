// Command serve waits for requests.
package main

import (
	"fmt"
	"os"
	"strconv"

	"example.com/export/internal/text"
)

func main() {
	fmt.Println("listening on", intFromEnv("SERVE_PORT", 8080), text.Slug("Hello You"))
}

func intFromEnv(key string, fallback int) int {
	port, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return fallback
	}
	if port < 0 {
		return -port
	}
	return port
}
