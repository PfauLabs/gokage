// Command shop adds up orders.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"example.com/shop/internal/shop"
)

type memory map[int]shop.Order

func (m memory) Get(id int) (shop.Order, error) { return m[id], nil }

func main() {
	var o shop.Order
	if err := json.NewDecoder(os.Stdin).Decode(&o); err != nil {
		panic(err)
	}
	sum, err := shop.Sum(memory{1: o}, 1)
	fmt.Println(sum, err, shop.Free, o.Customer, shop.Cents(3).Euros())
}
