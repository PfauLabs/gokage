// Command server can call proto.Retry, since its module requires that one.
package main

import (
	"fmt"
	"time"

	"example.com/fleet/proto"
)

func main() { fmt.Println(proto.Topic([]string{"a"}), retry(3), proto.Retry(3)) }

func retry(n int) time.Duration {
	wait := time.Duration(n*n) * 100 * time.Millisecond
	return min(wait, 30*time.Second)
}
