// Command gateway has a gokage.toml that uses most of its keys.
package main

import (
	"encoding/gob"
	"fmt"
	"os"

	"example.com/gateway/audit"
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
	n, _ := audit.Note(l.Rate)
	m, _ := audit.Count(n.Size)
	_ = audit.Record(m.Size)
	_ = os.Setenv("LEVEL", fmt.Sprint(m.Size))
	fmt.Println(sdk.Version, extra())
	return old.Run()
}

func main() {
	if err := run(); err != nil {
		fmt.Println(err)
	}
}
