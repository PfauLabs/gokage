package load

import (
	"bytes"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/PfauLabs/gokage/internal/facts"
)

type stored struct {
	Name    string
	Again   string
	Yes, No bool
	Small   int8
	Number  int64
	Big     uint64
	Bytes   []byte
	Empty   []string
	None    []string
	Pair    [2]string
	Inner   *part
	List    []part
	Table   map[string][]int32
}

type part struct {
	Name   string
	Number int64
}

func TestCodec(t *testing.T) {
	want := stored{
		Name: "gokage", Again: "gokage", Yes: true, Small: math.MinInt8, Number: math.MinInt64, Big: math.MaxUint64,
		Bytes: []byte{0, 0xff}, Empty: []string{}, Pair: [2]string{"", "五影"},
		Inner: &part{Name: "inner", Number: math.MaxInt64},
		List:  []part{{}, {Name: "inner"}},
		Table: map[string][]int32{"b": {-1, 0, 1}, "a": nil, "": {}},
	}
	data := marshal(&want)
	var got stored
	if err := unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v, %v instead of\n%+v", got, err, want)
	}
	for range 20 {
		if !bytes.Equal(marshal(&want), data) {
			t.Fatal("the same value gives other bytes")
		}
	}

	// A disk that was full or a crash leaves anything behind. It must not stop a run.
	for n := range data {
		var got stored
		if unmarshal(data[:n], &got) == nil {
			t.Errorf("%d of %d bytes count as an entry", n, len(data))
		}
		for bit := range 8 {
			broken := append([]byte(nil), data...)
			broken[n] ^= 1 << bit
			var got stored
			if unmarshal(broken, &got) != nil && !reflect.DeepEqual(got, stored{}) {
				t.Fatal("a broken entry leaves something behind")
			}
		}
	}
}

// TestCodecKeepsFacts loads this package and compares its facts after a trip through the cache.
func TestCodecKeepsFacts(t *testing.T) {
	p, err := Open(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOKAGE_CACHE", t.TempDir())
	r, err := p.Load(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range r.Program.Packages {
		var got facts.Package
		if err := unmarshal(marshal(want), &got); err != nil || !reflect.DeepEqual(&got, want) {
			t.Errorf("%s has other facts after the cache, %v", want.Path, err)
		}
	}
}
