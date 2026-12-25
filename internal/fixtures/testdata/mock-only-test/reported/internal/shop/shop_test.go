package shop

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"example.com/shop/internal/shoptest"
)

type mockStore struct{ orders map[int]Order }

func (m *mockStore) Get(id int) (Order, error) { return m.orders[id], nil }

// The mock gives back what the test has put into it.
func TestStoreGet(t *testing.T) {
	var s Store = &mockStore{orders: map[int]Order{1: {Total: 5}}}
	if o, err := s.Get(1); err != nil || o.Total != 5 {
		t.Fatal(o, err)
	}
}

// Assigning to fields works in every Go program.
func TestOrderFields(t *testing.T) {
	o := Order{Customer: "ann", Total: 7}
	if o.Customer != "ann" || o.Total != 7 {
		t.Fatal(o)
	}
}

// The code that hides names lives in this file alone.
func TestMask(t *testing.T) {
	if mask("ann") != "a**" {
		t.Fatal(mask("ann"))
	}
}

func mask(name string) string { return name[:1] + strings.Repeat("*", len(name)-1) }

// It checks nothing on top of that, and gets one finding only.
func TestCover(t *testing.T) { t.Log(cover("ann")) }

func cover(name string) string { return "[" + name + "]" }

// These can break with the production code or the world.

func TestSum(t *testing.T) {
	if n, err := Sum(&mockStore{orders: orders(3)}, 1); err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func orders(total int) map[int]Order { return map[int]Order{1: {Total: total}} }

func TestFree(t *testing.T) {
	if Free != 50 {
		t.Fatal(Free)
	}
}

func TestCents(t *testing.T) {
	var euros interface{ Euros() int } = Cents(250)
	if euros.Euros() != 2 {
		t.Fatal(euros)
	}
}

func TestTags(t *testing.T) {
	data, err := json.Marshal(Order{Total: 1})
	if err != nil || !strings.Contains(string(data), `"total"`) {
		t.Fatal(string(data), err)
	}
}

func TestNumberOfFields(t *testing.T) {
	if n := reflect.TypeFor[Order]().NumField(); n != 2 {
		t.Fatal(n)
	}
}

func TestPackageComment(t *testing.T) {
	text, err := os.ReadFile("shop.go")
	if err != nil || !strings.HasPrefix(string(text), "// Package shop") {
		t.Fatal(err)
	}
}

// A test of a helper that other tests need.
func TestOrders(t *testing.T) {
	if len(orders(1)) != 1 {
		t.Fatal("one order expected")
	}
}

func TestLater(t *testing.T) { t.Skip("no discounts yet") }

func TestByHand(t *testing.T) {
	if os.Getenv("SHOP") != "" {
		t.Log(strings.ToUpper(os.Getenv("SHOP")))
	}
}

func TestInterface(t *testing.T) {
	var _ Store = &mockStore{}
	if strings.ToUpper("a") != "A" {
		t.Fatal("odd")
	}
}

func TestKit(t *testing.T) {
	n, err := Sum(&mockStore{orders: map[int]Order{1: {Total: shoptest.Price()}}}, 1)
	if err != nil || n != shoptest.Price() {
		t.Fatal(n, err)
	}
}
