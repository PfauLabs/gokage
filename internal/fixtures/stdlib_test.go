package fixtures

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PfauLabs/gokage/models"
)

// TestStdlibHelpers holds the models of stdlib-reimplementation against real code. The fixture
// `every` has a helper for each body in models/stdlib.toml, and its main function compares each
// with the call that gokage names, on nil, on empty values and others. Only a model with a note
// may give something else.
func TestStdlibHelpers(t *testing.T) {
	m, err := models.Load(models.Models{})
	if err != nil {
		t.Fatal(err)
	}
	bodies := 0
	for _, h := range m.Stdlib.Helpers {
		bodies += len(h.Code)
	}
	dir := filepath.Join("testdata", "stdlib-reimplementation", "every")
	if n := strings.Count(read(t, filepath.Join(dir, "expected.txt")), "warning[stdlib-reimplementation]"); n != bodies {
		t.Errorf("the fixture shows %d of the %d bodies", n, bodies)
	}
	run := exec.Command("go", "run", ".")
	run.Dir = copyProject(t, dir)
	if out, err := run.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
