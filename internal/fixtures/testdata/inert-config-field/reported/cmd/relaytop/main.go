// Command relaytop shows what the relay does.
package main

import (
	"fmt"

	"github.com/alecthomas/kingpin/v2"
)

func main() {
	app := kingpin.New("relaytop", "")
	app.Flag("wide", "use the whole screen").Hidden().Bool()
	app.Flag("dump", "write and end").Hidden().Action(dump).Bool()
	once := app.Flag("once", "do not repeat").Hidden().Bool()
	fmt.Println(*once)
}

func dump() error { return nil }
