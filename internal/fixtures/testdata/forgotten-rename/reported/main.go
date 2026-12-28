// Command frames cuts frames for pictures.
package main

import (
	"flag"
	"fmt"
)

type frame struct {
	Colors, Material *string
	Label            string
}

// order has settings that may be missing.
type order struct {
	Colors, Material, Wish *string
}

func apply(f *frame, o *order) {
	if o.Colors != nil {
		f.Colors = o.Colors
	}
	if o.Material != nil {
		f.Material = o.Colors
	}
	if o.Wish != nil {
		f.Label = *o.Wish
	}
}

type options struct {
	host, port, user string
	depth            int
}

func parse(o *options) {
	flag.StringVar(&o.host, "host", "", "where the pictures are")
	flag.StringVar(&o.host, "port", "", "and at which port")
	flag.StringVar(&o.user, "login", "", "who asks")
	flag.IntVar(&o.depth, "depth", 0, "how far to go")
	flag.IntVar(&o.depth, "d", 0, "the same in short")
	var owner, tenant string
	flag.StringVar(&owner, "owner", "", "whose house it is")
	flag.StringVar(&owner, "tenant", "", "who works there")
	flag.Parse()
	fmt.Println(owner, tenant)
}

// settings come from a file. The library gives both fields the first value, or none.
type settings struct {
	Allowed  []string `yaml:"allowed" example:"oak"`
	Excluded []string `yaml:"allowed" example:"oak"`
	Limit    int      `yaml:"limit"`
}

func main() {
	var o options
	parse(&o)
	var f frame
	apply(&f, &order{})
	s := settings{Allowed: []string{"oak"}, Excluded: []string{"pine"}, Limit: 3}
	fmt.Println(f, o.host, o.port, o.user, o.depth, s.Allowed, s.Excluded, s.Limit)
}
