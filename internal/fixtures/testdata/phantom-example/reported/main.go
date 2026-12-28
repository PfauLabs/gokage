// Command ferry asks for the tide.
package main

import (
	"fmt"

	"example.com/ferry/tide"
)

func main() { fmt.Println(tide.Now(), tide.New("harbor").Name) }
