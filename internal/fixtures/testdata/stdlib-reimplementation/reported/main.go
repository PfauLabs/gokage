// Command stock prints what is in the store.
package main

import (
	"fmt"
	"os"

	"example.com/stock/internal/report"
	"example.com/stock/internal/shop"
	"example.com/stock/internal/stock"
)

func main() {
	items := stock.Load(os.Args[1:])
	fmt.Println(report.Lines(items))
	s := &shop.Shop{Name: "Corner", Shelves: os.Args, Rooms: len(os.Args), Owner: &shop.Owner{Name: "Kim"}}
	fmt.Println(shop.Open("Monday"), s.Has("tea"), s.Sign(), s.Size(), shop.Goods(), shop.Listed("tea,ink", "ink"), s.Line())
	fmt.Println(s.Contact(nil), s.First(nil), s.Home(nil), shop.Share(nil, 6, 2), shop.Drinks("ink", "tea"), shop.Prices(nil), s.Number(), s.Title(), s.Copy(), s.Year(nil), market(&shop.Owner{Name: "Jo"}))
}

func market(o *shop.Owner) bool {
	return shop.Stall{Owner: o, Place: &shop.Place{Street: "Quay"}}.Near(nil)
}
