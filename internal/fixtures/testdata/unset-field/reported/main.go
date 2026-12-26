// Command search finds hotels.
package main

import (
	"fmt"

	"example.com/search/internal/hotels"
)

func main() {
	found, err := hotels.Search(hotels.Options{City: "Tbilisi"})
	fmt.Println(found, err)
}
