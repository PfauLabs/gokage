package frame

import "strings"

// Customer has a frame made.
type Customer struct{ ID string }

// Shop makes frames.
type Shop struct{ ID, Street string }

// GetTown is where the shop is.
func (s *Shop) GetTown() string { return s.Street }

// Order is what a customer wants of a shop.
type Order struct {
	CustomerID, ShopID string
	Glass, Wood        string
}

func place(shopID, customerID string) string { return shopID + "/" + customerID }

func send(street, town string) { println(street, town) }

// NewOrder writes an order down.
func NewOrder(customer Customer, shop *Shop, glass, wood string) *Order {
	println(place(customer.ID, shop.ID))
	println(place(shop.ID, customer.ID+"x"))
	send(shop.GetTown(), strings.TrimSpace(shop.Street))
	return &Order{CustomerID: shop.ID, ShopID: customer.ID, Glass: wood, Wood: glass}
}

// parts gives the name of the glass and that of the wood.
func (o *Order) parts() (glass, wood string) { return o.Glass, o.Wood }

// price has its results in the other order than it says.
func (o *Order) price() (net, tax int) {
	tax = len(o.Glass)
	net = tax * 5
	return tax, net
}

// Label is what stands on the parcel.
func (o *Order) Label() string {
	wood, glass := o.parts()
	tax, net := o.price()
	return o.CustomerID + o.ShopID + wood + glass + strings.Repeat("*", net+tax)
}
