// Package cart holds what a customer wants to buy.
package cart

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Cart is a list of items.
type Cart struct {
	items map[string]int
	note  Note
}

// New makes an empty cart.
func New() *Cart { return &Cart{items: map[string]int{}} }

// Add puts items in the cart.
func (c *Cart) Add(name string, n int) { c.items[name] += n }

// String is alive: fmt.Println calls it through fmt.Stringer.
func (c *Cart) String() string { return fmt.Sprint(len(c.items), c.note.text) }

// Remove has a test and no user.
func (c *Cart) Remove(name string) { delete(c.items, name) }

// Clear has neither.
func (c *Cart) Clear() { clear(c.items) }

// Note is part of a Cart, which becomes an interface value.
type Note struct{ text string }

// MarshalJSON is alive: encoding/json looks for it in every field.
func (n Note) MarshalJSON() ([]byte, error) { return json.Marshal(n.text) }

// Coupon is a type that nobody makes.
type Coupon struct{ Code string }

// Valid goes with its type.
func (c Coupon) Valid() bool { return strings.HasPrefix(c.Code, "C") }

// ErrEmpty is never returned.
var ErrEmpty = errors.New("cart is empty")

// Size counts the items; nobody asks but TestRemove.
func Size(c *Cart) int { return len(c.items) }
