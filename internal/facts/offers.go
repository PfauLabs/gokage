package facts

// Offer is a setting that a file for people names and that no code of the project or of its
// dependencies knows.
type Offer struct {
	// Name is the flag without its dashes or the variable of the environment.
	Name string
	// Flag: it is a flag. Else it is a variable of the environment.
	Flag bool
	// Command is the command of the project that the text calls with the flag.
	Command string
	// At holds the places in the order of the files, by their paths from the root.
	At []Place
	// Similar: the code has a name that a library may turn into this one, such as port for the
	// variable APP_PORT, or LogLevel for the flag log-level.
	Similar bool
}

// Place is a part of a line in a file that is no Go code. Columns count characters from 1.
type Place struct {
	Path                 string
	Line, Column, EndCol int
}

// Offered is what files for people offer.
type Offered struct {
	Offers []Offer
	// Comments are those in these files that speak to gokage, written as in Go.
	Comments []DocComment
}

// DocComment is a comment in a file that is no Go code.
type DocComment struct {
	Path string
	Comment
}
