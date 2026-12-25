package shop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// This file has functions and blocks that are small.

// Open and Shut are too small to be worth a function for both.
func Open(dir, name string) bool {
	path := filepath.Join(dir, strings.ToLower(name)+".open")
	if _, err := os.Stat(path); err != nil {
		return os.WriteFile(path, []byte(strings.TrimSpace(name)), 0o600) == nil
	}
	fmt.Println("there is", path, len(name))
	return len(dir) > 0
}

// Shut is like Open.
func Shut(dir, name string) bool {
	path := filepath.Join(dir, strings.ToLower(name)+".shut")
	if _, err := os.Stat(path); err != nil {
		return os.WriteFile(path, []byte(strings.TrimSpace(name)), 0o600) == nil
	}
	fmt.Println("there is", path, len(name))
	return len(dir) > 0
}

// Sweep shares a small block with Mop, which gives back one number.
func Sweep(rooms []string) int {
	fmt.Println("sweep")
	dust := 0
	for i, room := range rooms {
		if strings.HasPrefix(room, "#") {
			continue
		}
		if len(room) > 3 {
			dust += len(strings.TrimSpace(room)) + i
		}
		dust += strings.Count(room, "dust")
	}
	if dust > 9 || len(rooms) > 3 {
		fmt.Println("much", dust, len(rooms))
	}
	return dust * 2
}

// Mop does more with water.
func Mop(rooms []string, water int) int {
	fmt.Println("mop", water)
	dust := 0
	for i, room := range rooms {
		if strings.HasPrefix(room, "#") {
			continue
		}
		if len(room) > 3 {
			dust += len(strings.TrimSpace(room)) + i
		}
		dust += strings.Count(room, "dust")
	}
	if dust > 9 || len(rooms) > 3 {
		fmt.Println("much", dust, len(rooms))
	}
	return dust + water
}
