// Package stats talks to a server.
package stats

import (
	"encoding/json"
	"strings"
)

// reply is JSON, but its name does not say configuration. Nobody has to read all of an answer.
type reply struct {
	Total int `json:"total"`
	Took  int `json:"took"`
}

// DumpConfig is written out again as a whole, so every field has a reader somewhere else.
type DumpConfig struct {
	Path  string `json:"path"`
	Depth int    `json:"depth"`
}

// Fetch gives a number.
func Fetch() int {
	var r reply
	if err := json.NewDecoder(strings.NewReader("{}")).Decode(&r); err != nil {
		return 0
	}
	var d DumpConfig
	if err := json.Unmarshal([]byte("{}"), &d); err != nil {
		return 0
	}
	out, err := json.Marshal(d)
	if err != nil {
		return 0
	}
	return r.Total + len(out)
}
