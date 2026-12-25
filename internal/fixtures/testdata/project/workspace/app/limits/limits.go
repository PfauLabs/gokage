// Package limits belongs to the module of the command. The library uses Max, which keeps it
// alive.
package limits

// Max is the size of a frame.
const Max = 255

// Min has no user in either module.
func Min() int { return 1 }
