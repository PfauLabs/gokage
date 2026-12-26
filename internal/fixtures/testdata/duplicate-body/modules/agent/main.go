// Command agent does not depend on the proto module. Calling proto.Topic would add a
// requirement, so the advice is to find a place for the function.
package main

import (
	"fmt"
	"strings"
)

func main() { fmt.Println(topic([]string{"b"})) }

func topic(parts []string) string {
	path := strings.ToLower(strings.Join(parts, "/"))
	if path == "" {
		return "/"
	}
	if path == "all" {
		return "#"
	}
	return "/" + path + "/"
}
