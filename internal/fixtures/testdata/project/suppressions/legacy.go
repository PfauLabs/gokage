package main

//gokage:ignore-file unwired-code this file goes away with version 2

import "os"

func oldFormat() string { return "v1" }

func oldPath() string { return "/var/backup" }

func migrate() error {
	_ = os.Mkdir(oldPath(), 0o700)
	return os.Remove(oldPath() + "/v0")
}
