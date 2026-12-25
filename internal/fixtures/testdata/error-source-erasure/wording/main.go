// Command fetch shows what the advice says for each way to lose an error and to ask for it.
package main

import (
	"errors"
	"fmt"
	"os"

	"example.com/fetch/remote"
)

func main() {
	if err := remote.Get("a"); err == remote.ErrGone {
		fmt.Println("gone")
	}
	if err := remote.List("b"); errors.Is(err, remote.ErrGone) || errors.Is(err, remote.ErrBusy) {
		fmt.Println("gone or busy")
	}
	var slow *remote.SlowError
	if err := remote.Put("c"); errors.As(err, &slow) {
		fmt.Println(slow.Seconds)
	}
	if err := remote.Ping("d"); errors.Is(err, os.ErrNotExist) {
		fmt.Println("no address")
	}
}
