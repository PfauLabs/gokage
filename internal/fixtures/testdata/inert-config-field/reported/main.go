// Command relay passes mail on.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"example.com/relay/internal/config"
	"example.com/relay/internal/stats"
)

// options are the flags of the command.
type options struct {
	path    string
	wait    time.Duration
	verbose bool
	started time.Time
}

func main() {
	opts := options{started: time.Now()}
	flag.StringVar(&opts.path, "config", "relay.json", "where the configuration is")
	flag.DurationVar(&opts.wait, "wait", time.Second, "how long to wait for the server")
	flag.BoolVar(&opts.verbose, "v", false, "say more")
	flag.Parse()

	c, err := config.Load(opts.path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if opts.verbose {
		fmt.Println(c.Limits.Rate, c.TLS != nil)
	}
	fmt.Println(c.Addr(), stats.Fetch())
}
