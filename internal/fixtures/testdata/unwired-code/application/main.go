// Command mailer sends mail. Its packages are not below internal/, but the command reaches
// them all, so the module counts as an application.
package main

import (
	"fmt"
	"os"

	"mailer/address"
	"mailer/queue"
)

func main() {
	q := queue.New()
	for _, arg := range os.Args[1:] {
		if a, ok := address.Parse(arg); ok {
			q.Add(a)
		}
	}
	fmt.Println(q.Len())
}
