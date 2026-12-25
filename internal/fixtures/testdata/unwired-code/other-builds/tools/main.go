package main

import "example.com/term/internal/colors"

func main() {
	faint := colors.Palette()[0].Shine()
	println(faint)
}
