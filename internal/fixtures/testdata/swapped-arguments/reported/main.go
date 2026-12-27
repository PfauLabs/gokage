// Command frame draws a picture in a frame.
package main

import (
	"fmt"
	"net"
	"os"

	"example.com/frame/internal/frame"
)

func main() {
	host, port := "localhost", "8080"
	fmt.Println(net.JoinHostPort(port, host))
	pic := frame.Picture{Width: 40, Height: 30, Title: "Harbour"}
	pic.Turn()
	pic.Lend("hall", "corner shop")
	order := frame.NewOrder(frame.Customer{ID: "1", Street: "Quay"}, &frame.Shop{ID: "2", Street: "Hill"}, "clear", "oak")
	fmt.Println(order.Label(), order.Again())
	if err := pic.Save(os.Args[0]); err != nil {
		fmt.Println(err)
	}
}
