// Command weather prints what the station sends.
package main

import (
	"fmt"
	"os"

	"example.com/weather/internal/weather"
)

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(weather.Report(data))
	fmt.Println(weather.Stations(data))
	fmt.Println(weather.Name(data), weather.Labels(data))
	fmt.Println(string(weather.Rename(data, "roof")))
	fmt.Println(weather.Lookup(data, os.Args[2]))
	fmt.Println(weather.Alarms(data), weather.Sensor(data), weather.Height(data), weather.Pressure(data), weather.Needs(data))
	fmt.Println(weather.Configure(data), weather.Interval())
	fmt.Println(weather.Unit())
}
