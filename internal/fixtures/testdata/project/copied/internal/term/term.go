// Copyright 2013 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style license.

// Package term comes from the Go project.
package term

import "os"

// Run drops an error.
func Run() error {
	println("run")
	_ = os.Rename("a", "b")
	return os.Remove("c")
}

func unused() {}
