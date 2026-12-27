// Command relaypanel shows the relay in a browser.
package main

import (
	"context"
	"fmt"
	"os"

	"example.com/relay/internal/panel"
)

func main() {
	c, err := panel.Load("panel.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, p := range panel.Pages(c) {
		fmt.Println(p.Show(panel.With(context.Background(), c)))
	}
}
