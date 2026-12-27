package facts

// Program is everything a run knows: the packages of the workspace and what the loader saw
// around them.
type Program struct {
	Packages []*Package
	Modules  []Module
	// Names holds identifiers found in Go files that this build configuration leaves out, in
	// assembly and in templates. Code with such a name may have users the facts do not show.
	Names map[string]bool
	// TemplateNames holds those of Names that stand in templates.
	TemplateNames map[string]bool
	// Unchecked lists the Go files and the assembly among them.
	Unchecked []UncheckedFile
	// UncheckedTexts holds the string literals of one word in the Go files among them that are no
	// tests.
	UncheckedTexts map[string]bool
	// Offered finds what files for people offer. It reads files that nothing else needs.
	Offered func() *Offered
	// Foreign holds every interface found in the source of dependencies and the standard library,
	// unexported and local ones included, under each method it lists. Methods of interfaces that
	// it embeds are left out.
	Foreign map[MethodShape][][]MethodShape
}

// UncheckedFile is a file that this build configuration leaves out, or one of a module of its
// own.
type UncheckedFile struct {
	// Package is the import path of its directory, and Name what the package clause says;
	// empty for assembly.
	Package, Name string
	Imports       []string
	// Names holds the identifiers in it that the project declares too.
	Names []string
}

// Module is a main module of the run.
type Module struct {
	Path string
	// Dir is relative to the root, "." for the root itself.
	Dir string
}

// MethodShape is a method as far as syntax shows it.
type MethodShape struct {
	Name            string
	Params, Results int
}
