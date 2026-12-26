// Command backup shows every way to silence a finding, and the ones that do not work.
package main

import "os"

func main() {
	if err := backup(); err != nil {
		println(err.Error())
	}
}

func backup() error {
	//gokage:ignore dropped-error the next backup writes the file again
	_ = os.WriteFile("state", nil, 0o600)

	_ = os.Rename("state", "state.old") //gokage:ignore dropped-error the old state is optional

	//gokage:ignore dropped-error
	_ = os.Truncate("log", 0)

	//gokage:ignore silent-eror a rule name with a mistake
	_ = os.Symlink("log", "last")

	// gokage:ignore dropped-error a space after the slashes makes it an ordinary comment
	_ = os.Link("tmp", "temp")

	//gokage:ignore dropped-error nothing is wrong here any more
	println("done")
	return migrate()
}

// restore is called by a plugin.
//
//gokage:ignore unwired-code the plugin looks it up by name
func restore() {
	println("restore")
}

// purge does two things wrong, and a comment about one rule does not cover the other.
//
//gokage:ignore unwired-code kept for the next release
func purge() error {
	_ = os.Rename("trash", "gone")
	return os.Remove("gone")
}

// verify has a doc comment with a reason for both rules. It covers the whole function.
//
//gokage:ignore unwired-code,dropped-error called from a debugger, where nobody reads errors
func verify() error {
	_ = os.WriteFile("report", nil, 0o600)
	return os.Remove("report.old")
}
