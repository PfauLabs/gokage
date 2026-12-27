// Package weather reads the answers of a weather station.
package weather

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Report says what the station measured.
func Report(data []byte) string {
	var answer map[string]any
	if err := json.Unmarshal(data, &answer); err != nil {
		return err.Error()
	}
	place, _ := answer["place"].(string)
	wind, ok := answer["wind"].(map[string]any)
	if !ok {
		return place
	}
	speed, _ := wind["speed"].(float64)
	return fmt.Sprintf("%s: %.1f", place, speed)
}

// Stations lists the names and heights of all stations.
func Stations(data []byte) []string {
	answer := map[string]any{}
	if err := json.NewDecoder(strings.NewReader(string(data))).Decode(&answer); err != nil || len(answer) == 0 {
		return nil
	}
	return append(names(answer), owner(answer))
}

func names(answer map[string]any) []string {
	var out []string
	list, _ := answer["stations"].([]any)
	for _, item := range list {
		station, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name, _ := station["name"].(string)
		out = append(out, name)
	}
	return out
}

func owner(answer map[string]any) string {
	if answer["owner"] == nil {
		return "nobody"
	}
	fmt.Println("the owner is", answer["owner"])
	owner, _ := answer["owner"].(string)
	return owner
}

// Name reads two keys, for which a struct is not shorter.
func Name(data []byte) string {
	var answer map[string]any
	if err := json.Unmarshal(data, &answer); err != nil {
		return ""
	}
	return text(answer["name"].(string), answer["place"].(string))
}

func text(parts ...string) string { return strings.Join(parts, " ") }

// Labels cannot know the keys.
func Labels(data []byte) []string {
	var labels map[string]any
	if err := json.Unmarshal(data, &labels); err != nil {
		return nil
	}
	out := []string{labels["name"].(string), labels["place"].(string), labels["owner"].(string)}
	for key := range labels {
		out = append(out, key)
	}
	return out
}

// Rename keeps what it does not know.
func Rename(data []byte, name string) []byte {
	var station map[string]any
	if err := json.Unmarshal(data, &station); err != nil {
		return nil
	}
	println(text(station["name"].(string), station["place"].(string), station["owner"].(string)))
	station["name"] = name
	out, _ := json.Marshal(station)
	return out
}

// Lookup gets the key from its caller.
func Lookup(data []byte, key string) any {
	var station map[string]any
	if err := json.Unmarshal(data, &station); err != nil {
		return nil
	}
	println(text(station["name"].(string), station["place"].(string), station["owner"].(string)))
	return station[key]
}

// Alarms has a line for each alarm in the list.
func Alarms(data []byte) []string {
	var alarms []map[string]any
	if err := json.Unmarshal(data, &alarms); err != nil || len(alarms) == 0 {
		return nil
	}
	last := alarms[len(alarms)-1]
	var out []string
	if until, ok := last["until"]; ok { // a pointer in the struct does the same
		out = append(out, until.(string))
	}
	for _, alarm := range alarms {
		out = append(out, text(alarm["kind"].(string), alarm["since"].(string)))
	}
	return out
}

// settings is what the file says.
var settings map[string]any

// Configure reads the settings.
func Configure(data []byte) error {
	settings = map[string]any{}
	return json.Unmarshal(data, &settings)
}

// Unit is the one for temperatures and the one for the wind.
func Unit() (string, string) {
	return settings["temperature"].(string), settings["wind"].(string)
}

// Interval is the time between two measurements.
func Interval() float64 {
	seconds, _ := settings["interval"].(float64)
	return seconds
}

// Sensor reads two keys, and looks whether others are there.
func Sensor(data []byte) string {
	var sensor map[string]any
	if err := json.Unmarshal(data, &sensor); err != nil {
		return ""
	}
	if _, ok := sensor["broken"]; ok || sensor["state"] == "off" {
		return "off"
	}
	fmt.Println(sensor["note"])
	return text(sensor["id"].(string), sensor["maker"].(string))
}

// Height comes as a number or as a text.
func Height(data []byte) string {
	var place map[string]any
	if err := json.Unmarshal(data, &place); err != nil {
		return ""
	}
	name := text(place["name"].(string), place["country"].(string), place["zone"].(string))
	height, ok := place["height"].(string)
	if !ok {
		meters := place["height"].(float64)
		return fmt.Sprintf("%s %.0f m", name, meters)
	}
	return name + " " + height
}

// Pressure leaves the shape of the value to another function.
func Pressure(data []byte) string {
	var place map[string]any
	if err := json.Unmarshal(data, &place); err != nil {
		return ""
	}
	return text(place["name"].(string), place["country"].(string), place["zone"].(string), number(place["pressure"]))
}

func number(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%.1f", v)
	}
	return "?"
}

// Needs has names of packages for keys.
func Needs(data []byte) string {
	var file map[string]any
	if err := json.Unmarshal(data, &file); err != nil {
		return ""
	}
	require, _ := file["require"].(map[string]any)
	version, _ := require["weather.org/driver"].(string)
	return text(file["name"].(string), version)
}
