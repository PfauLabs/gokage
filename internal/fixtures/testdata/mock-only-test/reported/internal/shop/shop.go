// Package shop adds up orders.
package shop

// Order is what somebody has bought.
type Order struct {
	Customer string `json:"customer"`
	Total    int    `json:"total"`
}

// Store keeps orders.
type Store interface {
	Get(id int) (Order, error)
}

// Free is the total from which on the delivery costs nothing.
const Free = 50

// Cents is an amount of money.
type Cents int

// Euros leaves out the cents.
func (c Cents) Euros() int { return int(c) / 100 }

// Sum adds up the totals of some orders.
func Sum(s Store, ids ...int) (int, error) {
	sum := 0
	for _, id := range ids {
		o, err := s.Get(id)
		if err != nil {
			return 0, err
		}
		sum += o.Total
	}
	return sum, nil
}
