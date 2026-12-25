package main

import (
	"fmt"

	"example.com/shop/internal/cart"
)

func main() {
	c := cart.New()
	c.Add("tea", 3)
	fmt.Println(c)
	register()
}

// register is alive: main calls it.
func register() { handlers["total"] = total }

var handlers = map[string]func(int) int{}

func total(n int) int { return n + 1 }

func forgotten() int { return helperOfForgotten() }

func helperOfForgotten() int { return 2 }
