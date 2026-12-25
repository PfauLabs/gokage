// Command relaylog shows the log of the relay.
package main

import (
	"fmt"
	"os"

	"github.com/urfave/cli/v2"
)

func main() {
	var from, until string
	app := &cli.App{
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "level", Aliases: []string{"l"}, Usage: "the least level to show"},
			&cli.StringFlag{Name: "format", Usage: "text or json"},
			&cli.StringFlag{Name: "from", Destination: &from},
			&cli.StringFlag{Name: "until", Destination: &until},
			&cli.StringFlag{Name: "color", Action: paint},
		},
		Action: func(c *cli.Context) error {
			fmt.Println(c.String("l"), from)
			for _, name := range c.FlagNames() {
				fmt.Println(name, c.String(name))
			}
			return nil
		},
	}
	if err := app.Run(os.Args); err != nil {
		os.Exit(1)
	}
}

func paint(c *cli.Context, color string) error {
	fmt.Println(color)
	return nil
}
