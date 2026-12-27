// Command shop prints the numbers of a shop.
package main

import (
	"fmt"
	"os"

	"example.com/shop/internal/mail"
	"example.com/shop/internal/shop"
	"example.com/shop/internal/stats"
)

func main() {
	s := &shop.Store{Dir: os.Args[1]}
	orders, err := s.Orders()
	invoices, err2 := s.Invoices()
	if err != nil || err2 != nil {
		fmt.Println(err, err2)
		return
	}
	fmt.Println(stats.Size(int64(len(orders))), mail.Size(int64(len(invoices))))
	fmt.Println(s.Ship(os.Args[2], 1), s.Cancel(os.Args[2], 2), s.Compare(orders, invoices))
	fmt.Println(shop.Red(os.Args[2]), shop.Green(os.Args[2]), shop.Blue(os.Args[2]))
	fmt.Println(shop.Shorten(os.Args[2], 7), shop.Title(os.Args[2]))
	fmt.Println((&shop.Letter{}).Check(""), (&shop.Parcel{}).Check(""))
	quiet(orders)
	small(orders)
	shop.Print("a")
	shop.Send("a", "b")
	shop.Push(&shop.Node{}, &shop.Node{})
	shop.Pull(&shop.Node{}, &shop.Node{})
	fmt.Println(shop.Bill(os.Stdout, [][]string{orders}), mail.Index(os.Stdout, [][]string{invoices}))
}

func small(names []string) {
	fmt.Println(shop.Open("a", "b"), shop.Shut("a", "b"), shop.Sweep(names), shop.Mop(names, 3))
}

func quiet(names []string) {
	fmt.Println(shop.Counts([]int{len(names)}, "orders"), shop.Costs([]float64{0.5}, "invoices"))
	fmt.Println(shop.Front(), shop.Back(), shop.Head(names), shop.Foot(names), shop.Narrow(names, "a"), shop.Wide(names, "a"))
	fmt.Println(shop.Within(names, "a"), shop.Behind(names, "a"), shop.Either(names, "a"))
	fmt.Println(shop.Dense("a", "b", "c"), shop.Thick("a", "b", "c"), shop.First("a"), shop.Last("a"))
	fmt.Println(shop.Skim(names), shop.Scan(names), shop.Words(names), shop.Terms(names), shop.Always(names, "a"), shop.Sometimes(names, "a"))
}
