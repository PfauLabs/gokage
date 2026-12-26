package facts

// Mention is a constant in the code of From that could be a name, where no NameUse tells about it.
type Mention struct {
	From Key
	Name string
	// Member: it is a key of the map that the package variable From starts with.
	Member bool
	// Argument: the code compares something with `--name`, so it looks through the command line.
	Argument bool
}

// NameUse is a use of a library by a name: a call whose first text argument looks like one, as
// in fs.Bool("verbose", ...) or cmd.Flags().GetBool("verbose"), a literal such as
// &cli.BoolFlag{Name: "verbose"}, or a comparison of a field, as in f.Name == "verbose".
type NameUse struct {
	From Key
	Pos  Pos
	// Callee is the function, as in Package.Foreign, the type of the literal, such as
	// "github.com/urfave/cli/v2.BoolFlag", or the field, as "flag.Flag.Name".
	Callee string
	// Names is empty when the name does not stand at this place.
	Names []string
	// Computed: a name that does not stand there comes out of a call, an addition or the
	// library, so that no constant has to hold it.
	Computed bool
	// Every: the name comes from the library, as in `for _, name := range c.FlagNames()`.
	Every bool
	// Unread: the value goes to a local variable that nothing reads, or nowhere.
	Unread bool
	// To is the package variable or field that gets the value, if one does.
	To Key
	// On is x in `x.Flags().Bool("verbose", ...)` if it is a package variable, or the function
	// that builds x. Through names the method, here Flags.
	On      Key
	Through string
	// Kept: the description or a comment says that the setting does nothing.
	Kept bool
}
