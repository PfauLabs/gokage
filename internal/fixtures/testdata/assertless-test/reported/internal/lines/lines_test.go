package lines

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"sync"
	"testing"
	"testing/slogtest"
)

// The difference is only logged.
func TestStrip(t *testing.T) {
	for in, want := range map[string]string{"2009/01/23 foo": "foo", "foo": "foo"} {
		t.Run(in, func(t *testing.T) {
			if got := Strip(in); got != want {
				t.Logf("Strip(%q) = %q; want %q", in, got, want)
			}
		})
	}
}

// The helper does no better.
func TestCount(t *testing.T) {
	show(t, "a\nb")
}

func show(t *testing.T, text string) {
	t.Helper()
	t.Log(Count(text))
}

// All of these can fail.

func TestDirect(t *testing.T) {
	if Strip("a b") != "b" {
		t.Error("the date is still there")
	}
}

func TestHelper(t *testing.T) { check(t, Count("a"), 1) }

func check(t *testing.T, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("got %d, want %d", got, want)
	}
}

func TestByName(t *testing.T) { t.Run("count", countOne) }

func countOne(t *testing.T) { check(t, Count(""), 1) }

func TestMethodValue(t *testing.T) { compare(Count("a"), 1, t.Fatal) }

func compare(got, want int, fail func(...any)) {
	if got != want {
		fail(got, want)
	}
}

type harness struct{ t *testing.T }

func (h harness) done() {
	if Count("a\nb") != 2 {
		h.t.Error("wrong count")
	}
}

func TestHarness(t *testing.T) {
	h := harness{t: t}
	h.done()
}

func TestMust(t *testing.T) { must(Count("a") == 1) }

func must(ok bool) {
	if !ok {
		panic("not ok")
	}
}

type reporter interface {
	Errorf(format string, args ...any)
}

func TestInterface(t *testing.T) { verify(t, Count("a")) }

func verify(r reporter, got int) {
	if got != 1 {
		r.Errorf("got %d", got)
	}
}

func TestLibrary(t *testing.T) {
	Strip("a")
	slogtest.Run(t, func(*testing.T) slog.Handler { return slog.DiscardHandler }, func(*testing.T) map[string]any { return nil })
}

func TestExit(t *testing.T) {
	if Count("a") != 1 {
		log.Fatal("wrong count")
	}
}

// The body of describe is hidden from the call graph, as is that of every function that touches C.
func TestHidden(t *testing.T) { describe(t, Strip("a b")) }

func describe(t *testing.T, got string) {
	if len(got) != len("b") {
		t.Error(got)
	}
}

// These say what they are for.

func TestEmptyDoesNotPanic(t *testing.T) { Strip("") }

func TestLong(t *testing.T) {
	Strip(fmt.Sprint(make([]byte, 1<<16))) // must not crash
}

func TestTwice(t *testing.T) {
	t.Run("without panic", func(*testing.T) { Strip(Strip("a b c")) })
}

func TestParallel(t *testing.T) {
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Count("a")
		}()
	}
	wg.Wait()
}

func TestTypes(t *testing.T) {
	var _ func(string) int = Count
	Count("a")
}

func TestLater(t *testing.T) {
	t.Skip("Strip has to learn about time zones first")
	Strip("a b")
}

func TestLaterToo(t *testing.T) { skipped(t) }

func skipped(t *testing.T) {
	t.Skip("not yet")
	Strip("a b")
}

func TestByHand(t *testing.T) {
	if os.Getenv("LOG_FILE") == "" {
		t.Skip("set LOG_FILE to see its lines")
	}
	t.Log(Count(os.Getenv("LOG_FILE")))
}

func TestNothing(t *testing.T) {}

var errOdd = errors.New("odd")

// A test function with other parameters is a helper.
func TestingHelper(t *testing.T, err error) { t.Log(errors.Is(err, errOdd), Count("a")) }

func TestWithHelper(t *testing.T) {
	TestingHelper(t, errOdd)
	check(t, Count("a"), 1)
}

// Each row of the table brings its own check, which only the run can tell.
func TestTable(t *testing.T) {
	for _, row := range []struct {
		want func(*testing.T, string)
		text string
	}{{want: isShort, text: "a b"}, {want: isEmpty, text: ""}} {
		row.want(t, Strip(row.text))
	}
}

func isShort(t *testing.T, s string) { check(t, len(s), 1) }

func isEmpty(t *testing.T, s string) { check(t, len(s), 0) }

var numbers = flag.Bool("numbers", false, "count a long text")

func TestNumbers(t *testing.T) {
	if !*numbers {
		t.Skip("run it with -numbers")
	}
	t.Log(Count("a long text"))
}
