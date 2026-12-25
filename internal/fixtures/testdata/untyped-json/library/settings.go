// Package settings reads a file. Other modules import it.
package settings

import (
	"encoding/json"
	"os"
)

// Shared may be read by everybody.
var Shared map[string]any

var own map[string]any

// Load fills both.
func Load(name string) error {
	data, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &own); err != nil {
		return err
	}
	return json.Unmarshal(data, &Shared)
}

// Set is another way to fill them, and no second finding.
func Set(data []byte) error {
	if err := json.Unmarshal(data, &own); err != nil {
		return err
	}
	return json.Unmarshal(data, &Shared)
}

// Own knows three keys.
func Own() (string, string, string) {
	return own["name"].(string), own["place"].(string), own["zone"].(string)
}

// Common knows three keys, and nobody can tell which ones the others know.
func Common() (string, string, string) {
	return Shared["name"].(string), Shared["place"].(string), Shared["zone"].(string)
}
