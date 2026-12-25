//go:build pro

package main

// extra exists because the configuration sets the tag.
func extra() string { return "pro" }

func unusedExtra() string { return "pro" }
