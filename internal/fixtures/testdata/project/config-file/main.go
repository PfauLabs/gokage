// Command gateway has a gokage.toml that uses most of its keys.
package main

import (
	"encoding/gob"
	"fmt"
	"os"

	"example.com/gateway/audit"
	"example.com/gateway/notes"
	"example.com/gateway/old"
	"example.com/gateway/sdk"
)

// limits is read with encoding/gob, which gokage takes for configuration only because
// `[models.config]` says so. The tag is what makes Burst a setting.
type limits struct {
	Rate  int `ini:"rate"`
	Burst int `ini:"burst"`
}

func run() error {
	f, err := os.Open("limits.gob")
	if err != nil {
		return err
	}
	defer f.Close()
	var l limits
	if err := gob.NewDecoder(f).Decode(&l); err != nil {
		return err
	}
	notes.Note(l.Rate)
	fmt.Println("Note saved.")
	notes.Count(l.Rate)
	fmt.Println("Count saved.")
	audit.Record(l.Rate)
	os.Setenv("LEVEL", fmt.Sprint(l.Rate))
	fmt.Println(sdk.Version, extra())
	return old.Run()
}

func main() {
	if err := run(); err != nil {
		fmt.Println(err)
	}
}
