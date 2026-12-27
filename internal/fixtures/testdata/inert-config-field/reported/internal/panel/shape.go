package panel

import "fmt"

type shape interface{ area() int }

type square struct{ side int }

func (s square) area() int { return s.side * s.side }

func init() { fmt.Println(shape.area(square{side: 2})) }
