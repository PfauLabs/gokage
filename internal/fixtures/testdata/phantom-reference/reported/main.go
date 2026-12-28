// Command harbor lets ships in.
package main

import (
	"fmt"
	"os"

	"example.com/ferry/internal/auth"
	"example.com/ferry/internal/store"
)

func main() {
	s := store.Open(os.Args[1])
	fmt.Println(auth.Allowed(auth.PermissionRead), s.Ship("Anna"), berth(3), newest([]int{1, 2}), s.Retries())
}

// berth asks auth.PermissionWrite for nothing. A ship needs auth.PermissionRead only.
func berth(n int) int { return n + 1 }

// findNewest gives the last ship that came in.
func newest(ships []int) int { return ships[len(ships)-1] }
