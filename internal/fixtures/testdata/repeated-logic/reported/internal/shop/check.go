package shop

import (
	"fmt"
	"strings"
)

// Letter goes out by mail.
type Letter struct {
	Address string
	Stamps  int
}

// Parcel goes out by truck.
type Parcel struct {
	Address string
	Weight  int
}

// Check finds mistakes in an address. The two methods belong to different types.
func (l *Letter) Check(country string) error {
	lines := strings.Split(strings.TrimSpace(l.Address), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) == "" {
		return fmt.Errorf("address %q is too short", l.Address)
	}
	last := strings.ToUpper(lines[len(lines)-1])
	if country != "" && last != strings.ToUpper(country) {
		return fmt.Errorf("address %q is not in %s", l.Address, country)
	}
	return nil
}

// Check finds mistakes in an address.
func (p *Parcel) Check(country string) error {
	lines := strings.Split(strings.TrimSpace(p.Address), "\n")
	if len(lines) < 3 || strings.TrimSpace(lines[0]) == "" {
		return fmt.Errorf("address %q is too short", p.Address)
	}
	last := strings.ToUpper(lines[len(lines)-1])
	if country != "" && last != strings.ToUpper(country) {
		return fmt.Errorf("address %q is not in %s", p.Address, country)
	}
	return nil
}
