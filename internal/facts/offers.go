package facts

// Offer is something that a file for people names and that the project does not have: a setting that no
// code of the project or of its dependencies knows, or a part of a command that does not exist.
type Offer struct {
	Kind OfferKind
	// Name is what is missing: a variable, the path of a package, a target of make or a name in an example.
	Name string
	// Command is what stands before it: `go install`, or the path of the package that an example uses.
	Command string
	// At holds the places in the order of the files, by their paths from the root.
	At []Place
	// Similar: the code has a name that a library may turn into this one, such as port for the
	// variable APP_PORT.
	Similar bool
}

// OfferKind says what an Offer names.
type OfferKind int8

// The kinds of offers.
const (
	OfferVariable OfferKind = iota // a variable in an example of an environment
	OfferPackage                   // go run ./cmd/tool
	OfferTarget                    // make target
	OfferExample                   // pkg.Name in Go code, with the path of the package as the command
	OfferImport                    // import "example.com/m/pkg"
	OfferName                      // a name in a comment; never in Offered.Offers
)

// Place is a part of a line in a file that is no Go code. Columns count characters from 1.
type Place struct {
	Path                 string
	Line, Column, EndCol int
}

// Offered is what files for people offer.
type Offered struct {
	Offers []Offer
	// Missing holds the names of References that stand in no code, sorted.
	Missing []string
	// Comments are those in these files that speak to gokage, written as in Go.
	Comments []DocComment
}

// DocComment is a comment in a file that is no Go code.
type DocComment struct {
	Path string
	Comment
}
