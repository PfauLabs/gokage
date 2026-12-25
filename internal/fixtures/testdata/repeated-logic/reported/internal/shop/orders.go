package shop

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Ship sends an order out.
func (s *Store) Ship(order string, count int) error {
	name := filepath.Join(s.Dir, order+".txt")
	data, err := os.ReadFile(name)
	if err != nil {
		return fmt.Errorf("order %s: %w", order, err)
	}
	fields := strings.Fields(string(data))
	if len(fields) < 2 || fields[0] != order {
		return errors.New("not an order: " + name)
	}
	have, err := strconv.Atoi(strings.TrimPrefix(fields[1], "x"))
	if err != nil {
		return fmt.Errorf("count of %s: %w", order, err)
	}
	if have < count {
		return errors.New("not enough of " + order)
	}
	err = os.WriteFile(name, []byte(order+" "+strconv.Itoa(have-count)), 0o600)
	return err
}

// Cancel puts the goods of an order back.
func (s *Store) Cancel(order string, count int) error {
	if count == 0 {
		return nil
	}
	path := filepath.Join(s.Dir, order+".txt")
	text, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("order %s: %w", order, err)
	}
	parts := strings.Fields(string(text))
	if len(parts) < 2 || parts[0] != order {
		return errors.New("not an order: " + path)
	}
	left, err := strconv.Atoi(strings.TrimPrefix(parts[1], "x"))
	if err != nil {
		return fmt.Errorf("count of %s: %w", order, err)
	}
	err = os.WriteFile(path, []byte(order+" "+strconv.Itoa(left+count)), 0o600)
	return err
}

// Compare looks at two lists for the longest names.
func (s *Store) Compare(orders, invoices []string) string {
	longest := ""
	for _, name := range orders {
		name = strings.TrimSuffix(strings.TrimSpace(name), ".txt")
		if name == "" || strings.HasPrefix(name, "#") {
			fmt.Println("no name", s.Dir)
			continue
		}
		if len(name) > len(longest) || len(name) == len(longest) && name < longest {
			longest = name
		}
		if strings.Contains(name, " ") || len(name) > 80 {
			fmt.Println("odd name", name, s.Dir)
			break
		}
		if len(longest) > 40 && !strings.Contains(longest, "-") {
			fmt.Println("long name", strings.ToUpper(longest), s.Dir)
		}
	}
	first := longest
	longest = ""
	for _, name := range invoices {
		name = strings.TrimSuffix(strings.TrimSpace(name), ".txt")
		if name == "" || strings.HasPrefix(name, "#") {
			fmt.Println("no name", s.Dir)
			continue
		}
		if len(name) > len(longest) || len(name) == len(longest) && name < longest {
			longest = name
		}
		if strings.Contains(name, " ") || len(name) > 80 {
			fmt.Println("odd name", name, s.Dir)
			break
		}
		if len(longest) > 40 && !strings.Contains(longest, "-") {
			fmt.Println("long name", strings.ToUpper(longest), s.Dir)
		}
	}
	return first + longest
}

// Node is one of a chain.
type Node struct {
	Left, Right *Node
	Count       int
}

// Push moves a node to the right. Pull is its mirror image.
func Push(a, b *Node) {
	if a.Left != nil && a.Left.Count > b.Count {
		a.Left.Right = b.Left
		b.Left = a.Left
	}
	if b.Right != nil && b.Right.Count > a.Count {
		b.Right.Left = a.Right
		a.Right = b.Right
	}
	if a.Left != nil && b.Left != nil && a.Left.Count == b.Left.Count {
		a.Left.Count += b.Left.Count
		b.Left.Count = 0
	}
	println(a.Left != nil, b.Left != nil, a.Right != nil, b.Right != nil)
}

// Pull moves a node to the left.
func Pull(a, b *Node) {
	if a.Right != nil && a.Right.Count > b.Count {
		a.Right.Left = b.Right
		b.Right = a.Right
	}
	if b.Left != nil && b.Left.Count > a.Count {
		b.Left.Right = a.Left
		a.Left = b.Left
	}
	if a.Right != nil && b.Right != nil && a.Right.Count == b.Right.Count {
		a.Right.Count += b.Right.Count
		b.Right.Count = 0
	}
	println(a.Right != nil, b.Right != nil, a.Left != nil, b.Left != nil)
}
