package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Inputs with the edge cases: nil, empty, one element, repeated ones, the zero value.
var (
	texts       = []string{"", "a", "b", "ab", " ", "b a", "aab", "ä"}
	numbers     = []int{0, 1, 2, 7, 1234, -3}
	floats      = []float64{0, math.Copysign(0, -1), 1.5, -2, math.Inf(-1)}
	byteValues  = []byte{0, 'a', ' ', 0xc3}
	runes       = []rune{0, 'a', 'ä'}
	errs        = []error{nil, errors.New("one"), errors.New("two")}
	pointers    = []*string{nil, new(string), new(string)}
	tests       = []func(string) bool{func(s string) bool { return s == "" }, func(s string) bool { return s > "a" }}
	runeTests   = []func(rune) bool{unicode.IsSpace, unicode.IsLetter}
	lists       = [][]string{nil, {}, {""}, {"a"}, {"x"}, {"a", "b"}, {"b", "a", "b"}, {"", "a"}}
	numberLists = [][]int{nil, {}, {0}, {0, 7}, {3, 1, 2}}
	failures    = [][]error{nil, {nil}, {nil, errs[1], errs[2]}}
	maps1       = []map[string]int{nil, {}, {"b": 1, "a": 0}, {"a": 0, "b": 1}, {"a": 0}, {"b": 2, "a": 0}, {"c": 0, "b": 1}}
	maps2       = []map[int]int{nil, {}, {3: 1, 1: 1}}
	sets        = []map[string]struct{}{nil, {}, {"a": {}}, {"b": {}}}
)

// check compares what a helper gives with what gokage says to call instead. A helper with a
// note in the model differs somewhere, and the others nowhere.
func check(name string, noted bool, differs bool) {
	if noted != differs {
		fmt.Printf("%s: differs is %v, and there is a note is %v\n", name, differs, noted)
		os.Exit(1)
	}
}

func same(x, y []any) bool {
	if a, ok := x[0].(float64); ok && math.Signbit(a) != math.Signbit(y[0].(float64)) {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// sorted hides the order that a map gives.
func sorted[T cmp.Ordered](list []T) []T {
	slices.Sort(list)
	return list
}

func main() {
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains1(p0, p1)}, []any{slices.Contains(p0, p1)})
			}
		}
		check("slicesContains1", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains2(p0, p1)}, []any{slices.Contains(p0, p1)})
			}
		}
		check("slicesContains2", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains3(p0, p1)}, []any{slices.Contains(p0, p1)})
			}
		}
		check("slicesContains3", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains4(p0, p1)}, []any{slices.Contains(p0, p1)})
			}
		}
		check("slicesContains4", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains5(p0, p1)}, []any{slices.Contains(p0, p1)})
			}
		}
		check("slicesContains5", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains6(p0, p1)}, []any{slices.Contains(p0, p1)})
			}
		}
		check("slicesContains6", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains7(p0, p1)}, []any{slices.Contains(p0, p1)})
			}
		}
		check("slicesContains7", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesContains8(p0, p1)}, []any{!slices.Contains(p0, p1)})
			}
		}
		check("slicesContains8", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range tests {
				differs = differs || !same([]any{slicesContainsfunc9(p0, p1)}, []any{slices.ContainsFunc(p0, p1)})
			}
		}
		check("slicesContainsfunc9", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesIndex10(p0, p1)}, []any{slices.Index(p0, p1)})
			}
		}
		check("slicesIndex10", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesIndex11(p0, p1)}, []any{slices.Index(p0, p1)})
			}
		}
		check("slicesIndex11", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{slicesIndex12(p0, p1)}, []any{slices.Index(p0, p1)})
			}
		}
		check("slicesIndex12", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range tests {
				differs = differs || !same([]any{slicesIndexfunc13(p0, p1)}, []any{slices.IndexFunc(p0, p1)})
			}
		}
		check("slicesIndexfunc13", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range lists {
				differs = differs || !same([]any{slicesEqual14(p0, p1)}, []any{slices.Equal(p0, p1)})
			}
		}
		check("slicesEqual14", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range lists {
				differs = differs || !same([]any{slicesEqual15(p0, p1)}, []any{slices.Equal(p0, p1)})
			}
		}
		check("slicesEqual15", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range lists {
				differs = differs || !same([]any{slicesEqual16(p0, p1)}, []any{slices.Equal(p0, p1)})
			}
		}
		check("slicesEqual16", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range lists {
				differs = differs || !same([]any{slicesEqual17(p0, p1)}, []any{slices.Equal(p0, p1)})
			}
		}
		check("slicesEqual17", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			if len(p0) == 0 {
				continue
			}
			differs = differs || !same([]any{slicesMax18(p0)}, []any{slices.Max(p0)})
		}
		check("slicesMax18", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			if len(p0) == 0 {
				continue
			}
			differs = differs || !same([]any{slicesMax19(p0)}, []any{slices.Max(p0)})
		}
		check("slicesMax19", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			if len(p0) == 0 {
				continue
			}
			differs = differs || !same([]any{slicesMin20(p0)}, []any{slices.Min(p0)})
		}
		check("slicesMin20", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			if len(p0) == 0 {
				continue
			}
			differs = differs || !same([]any{slicesMin21(p0)}, []any{slices.Min(p0)})
		}
		check("slicesMin21", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			a, b := slices.Clone(p0), slices.Clone(p0)
			slicesReverse22(a)
			slices.Reverse(b)
			differs = differs || !same([]any{a}, []any{b})
		}
		check("slicesReverse22", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			a, b := slices.Clone(p0), slices.Clone(p0)
			slicesReverse23(a)
			slices.Reverse(b)
			differs = differs || !same([]any{a}, []any{b})
		}
		check("slicesReverse23", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			a, b := slices.Clone(p0), slices.Clone(p0)
			slicesReverse24(a)
			slices.Reverse(b)
			differs = differs || !same([]any{a}, []any{b})
		}
		check("slicesReverse24", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone25(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone25", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone26(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone26", true, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone27(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone27", true, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone28(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone28", true, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone29(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone29", true, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone30(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone30", true, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone31(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone31", true, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{slicesClone32(p0)}, []any{slices.Clone(p0)})
		}
		check("slicesClone32", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted33(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted33", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps2 {
			differs = differs || !same([]any{slicesSorted34(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted34", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted35(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted35", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted36(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted36", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps2 {
			differs = differs || !same([]any{slicesSorted37(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted37", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted38(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted38", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted39(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted39", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted40(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted40", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted41(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted41", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps2 {
			differs = differs || !same([]any{slicesSorted42(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted42", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted43(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted43", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted44(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted44", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted45(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted45", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted46(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted46", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps2 {
			differs = differs || !same([]any{slicesSorted47(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted47", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted48(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted48", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted49(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted49", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps2 {
			differs = differs || !same([]any{slicesSorted50(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted50", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted51(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted51", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted52(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted52", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{slicesSorted53(p0)}, []any{slices.Sorted(maps.Keys(p0))})
		}
		check("slicesSorted53", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect54(p0))}, []any{sorted(slices.Collect(maps.Keys(p0)))})
		}
		check("slicesCollect54", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect55(p0))}, []any{sorted(slices.Collect(maps.Keys(p0)))})
		}
		check("slicesCollect55", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect56(p0))}, []any{sorted(slices.Collect(maps.Keys(p0)))})
		}
		check("slicesCollect56", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect57(p0))}, []any{sorted(slices.Collect(maps.Keys(p0)))})
		}
		check("slicesCollect57", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect58(p0))}, []any{sorted(slices.Collect(maps.Values(p0)))})
		}
		check("slicesCollect58", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect59(p0))}, []any{sorted(slices.Collect(maps.Values(p0)))})
		}
		check("slicesCollect59", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect60(p0))}, []any{sorted(slices.Collect(maps.Values(p0)))})
		}
		check("slicesCollect60", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{sorted(slicesCollect61(p0))}, []any{sorted(slices.Collect(maps.Values(p0)))})
		}
		check("slicesCollect61", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{mapsClone62(p0)}, []any{maps.Clone(p0)})
		}
		check("mapsClone62", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			differs = differs || !same([]any{mapsClone63(p0)}, []any{maps.Clone(p0)})
		}
		check("mapsClone63", true, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			for _, p1 := range maps1 {
				if p0 == nil {
					continue
				}
				a, b := maps.Clone(p0), maps.Clone(p0)
				mapsCopy64(a, p1)
				maps.Copy(b, p1)
				differs = differs || !same([]any{a}, []any{b})
			}
		}
		check("mapsCopy64", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			for _, p1 := range maps1 {
				differs = differs || !same([]any{mapsEqual65(p0, p1)}, []any{maps.Equal(p0, p1)})
			}
		}
		check("mapsEqual65", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			for _, p1 := range maps1 {
				differs = differs || !same([]any{mapsEqual66(p0, p1)}, []any{maps.Equal(p0, p1)})
			}
		}
		check("mapsEqual66", false, differs)
	}
	{
		differs := false
		for _, p0 := range sets {
			for _, p1 := range sets {
				differs = differs || !same([]any{mapsEqual67(p0, p1)}, []any{maps.Equal(p0, p1)})
			}
		}
		check("mapsEqual67", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range runeTests {
				differs = differs || !same([]any{stringsContainsfunc68(p0, p1)}, []any{strings.ContainsFunc(p0, p1)})
			}
		}
		check("stringsContainsfunc68", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range runes {
				differs = differs || !same([]any{stringsContainsrune69(p0, p1)}, []any{strings.ContainsRune(p0, p1)})
			}
		}
		check("stringsContainsrune69", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContainsany70(p0, p1)}, []any{strings.ContainsAny(p0, p1)})
			}
		}
		check("stringsContainsany70", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range byteValues {
				differs = differs || !same([]any{stringsIndexbyte71(p0, p1)}, []any{strings.IndexByte(p0, p1) >= 0})
			}
		}
		check("stringsIndexbyte71", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range byteValues {
				differs = differs || !same([]any{stringsIndexbyte72(p0, p1)}, []any{strings.IndexByte(p0, p1) >= 0})
			}
		}
		check("stringsIndexbyte72", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains73(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains73", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains74(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains74", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains75(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains75", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains76(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains76", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains77(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains77", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains78(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains78", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains79(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains79", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains80(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains80", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsContains81(p0, p1)}, []any{strings.Contains(p0, p1)})
			}
		}
		check("stringsContains81", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsIndex82(p0, p1)}, []any{strings.Index(p0, p1)})
			}
		}
		check("stringsIndex82", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsIndex83(p0, p1)}, []any{strings.Index(p0, p1)})
			}
		}
		check("stringsIndex83", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsIndex84(p0, p1)}, []any{strings.Index(p0, p1)})
			}
		}
		check("stringsIndex84", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsHasprefix85(p0, p1)}, []any{strings.HasPrefix(p0, p1)})
			}
		}
		check("stringsHasprefix85", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsHassuffix86(p0, p1)}, []any{strings.HasSuffix(p0, p1)})
			}
		}
		check("stringsHassuffix86", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsTrimprefix87(p0, p1)}, []any{strings.TrimPrefix(p0, p1)})
			}
		}
		check("stringsTrimprefix87", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsTrimprefix88(p0, p1)}, []any{strings.TrimPrefix(p0, p1)})
			}
		}
		check("stringsTrimprefix88", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsTrimsuffix89(p0, p1)}, []any{strings.TrimSuffix(p0, p1)})
			}
		}
		check("stringsTrimsuffix89", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsTrimsuffix90(p0, p1)}, []any{strings.TrimSuffix(p0, p1)})
			}
		}
		check("stringsTrimsuffix90", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				a, b := stringsCutprefix91(p0, p1)
				c, d := strings.CutPrefix(p0, p1)
				differs = differs || a != c || b != d
			}
		}
		check("stringsCutprefix91", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				a, b := stringsCutprefix92(p0, p1)
				c, d := strings.CutPrefix(p0, p1)
				differs = differs || a != c || b != d
			}
		}
		check("stringsCutprefix92", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				a, b := stringsCutsuffix93(p0, p1)
				c, d := strings.CutSuffix(p0, p1)
				differs = differs || a != c || b != d
			}
		}
		check("stringsCutsuffix93", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				a, b := stringsCutsuffix94(p0, p1)
				c, d := strings.CutSuffix(p0, p1)
				differs = differs || a != c || b != d
			}
		}
		check("stringsCutsuffix94", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin95(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin95", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin96(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin96", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin97(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin97", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin98(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin98", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin99(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin99", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin100(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin100", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin101(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin101", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin102(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin102", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			for _, p1 := range texts {
				differs = differs || !same([]any{stringsJoin103(p0, p1)}, []any{strings.Join(p0, p1)})
			}
		}
		check("stringsJoin103", false, differs)
	}
	{
		differs := false
		for _, p0 := range numbers {
			differs = differs || !same([]any{strconvItoa104(p0)}, []any{strconv.Itoa(p0)})
		}
		check("strconvItoa104", false, differs)
	}
	{
		differs := false
		for _, p0 := range numbers {
			differs = differs || !same([]any{strconvItoa105(p0)}, []any{strconv.Itoa(p0)})
		}
		check("strconvItoa105", false, differs)
	}
	{
		differs := false
		for _, p0 := range numbers {
			differs = differs || !same([]any{strconvItoa106(p0)}, []any{strconv.Itoa(p0)})
		}
		check("strconvItoa106", true, differs)
	}
	{
		differs := false
		for _, p0 := range numbers {
			differs = differs || !same([]any{strconvItoa107(p0)}, []any{strconv.Itoa(p0)})
		}
		check("strconvItoa107", true, differs)
	}
	{
		differs := false
		for _, p0 := range numbers {
			differs = differs || !same([]any{strconvItoa108(p0)}, []any{strconv.Itoa(p0)})
		}
		check("strconvItoa108", true, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpOr109(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr109", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpOr110(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr110", false, differs)
	}
	{
		differs := false
		for _, p0 := range numbers {
			for _, p1 := range numbers {
				differs = differs || !same([]any{cmpOr111(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr111", false, differs)
	}
	{
		differs := false
		for _, p0 := range numbers {
			for _, p1 := range numbers {
				differs = differs || !same([]any{cmpOr112(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr112", false, differs)
	}
	{
		differs := false
		for _, p0 := range pointers {
			for _, p1 := range pointers {
				differs = differs || !same([]any{cmpOr113(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr113", false, differs)
	}
	{
		differs := false
		for _, p0 := range pointers {
			for _, p1 := range pointers {
				differs = differs || !same([]any{cmpOr114(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr114", false, differs)
	}
	{
		differs := false
		for _, p0 := range errs {
			for _, p1 := range errs {
				differs = differs || !same([]any{cmpOr115(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr115", false, differs)
	}
	{
		differs := false
		for _, p0 := range errs {
			for _, p1 := range errs {
				differs = differs || !same([]any{cmpOr116(p0, p1)}, []any{cmp.Or(p0, p1)})
			}
		}
		check("cmpOr116", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				for _, p2 := range texts {
					differs = differs || !same([]any{cmpOr117(p0, p1, p2)}, []any{cmp.Or(p0, p1, p2)})
				}
			}
		}
		check("cmpOr117", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			differs = differs || !same([]any{cmpOr118(p0...)}, []any{cmp.Or(p0...)})
		}
		check("cmpOr118", false, differs)
	}
	{
		differs := false
		for _, p0 := range numberLists {
			differs = differs || !same([]any{cmpOr119(p0...)}, []any{cmp.Or(p0...)})
		}
		check("cmpOr119", false, differs)
	}
	{
		differs := false
		for _, p0 := range failures {
			differs = differs || !same([]any{cmpOr120(p0...)}, []any{cmp.Or(p0...)})
		}
		check("cmpOr120", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpCompare121(p0, p1)}, []any{cmp.Compare(p0, p1)})
			}
		}
		check("cmpCompare121", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpCompare122(p0, p1)}, []any{cmp.Compare(p0, p1)})
			}
		}
		check("cmpCompare122", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpCompare123(p0, p1)}, []any{cmp.Compare(p0, p1)})
			}
		}
		check("cmpCompare123", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpCompare124(p0, p1)}, []any{cmp.Compare(p0, p1)})
			}
		}
		check("cmpCompare124", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpCompare125(p0, p1)}, []any{cmp.Compare(p0, p1)})
			}
		}
		check("cmpCompare125", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpCompare126(p0, p1)}, []any{cmp.Compare(p0, p1)})
			}
		}
		check("cmpCompare126", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{cmpCompare127(p0, p1)}, []any{cmp.Compare(p0, p1)})
			}
		}
		check("cmpCompare127", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{min128(p0, p1)}, []any{min(p0, p1)})
			}
		}
		check("min128", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{min129(p0, p1)}, []any{min(p0, p1)})
			}
		}
		check("min129", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{min130(p0, p1)}, []any{min(p0, p1)})
			}
		}
		check("min130", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{min131(p0, p1)}, []any{min(p0, p1)})
			}
		}
		check("min131", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{min132(p0, p1)}, []any{min(p0, p1)})
			}
		}
		check("min132", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{max133(p0, p1)}, []any{max(p0, p1)})
			}
		}
		check("max133", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{max134(p0, p1)}, []any{max(p0, p1)})
			}
		}
		check("max134", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{max135(p0, p1)}, []any{max(p0, p1)})
			}
		}
		check("max135", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{max136(p0, p1)}, []any{max(p0, p1)})
			}
		}
		check("max136", false, differs)
	}
	{
		differs := false
		for _, p0 := range texts {
			for _, p1 := range texts {
				differs = differs || !same([]any{max137(p0, p1)}, []any{max(p0, p1)})
			}
		}
		check("max137", false, differs)
	}
	{
		differs := false
		for _, p0 := range numberLists {
			a, b := slices.Clone(p0), slices.Clone(p0)
			clear138(a)
			clear(b)
			differs = differs || !same([]any{a}, []any{b})
		}
		check("clear138", false, differs)
	}
	{
		differs := false
		for _, p0 := range lists {
			a, b := slices.Clone(p0), slices.Clone(p0)
			clear139(a)
			clear(b)
			differs = differs || !same([]any{a}, []any{b})
		}
		check("clear139", false, differs)
	}
	{
		differs := false
		for _, p0 := range failures {
			a, b := slices.Clone(p0), slices.Clone(p0)
			clear140(a)
			clear(b)
			differs = differs || !same([]any{a}, []any{b})
		}
		check("clear140", false, differs)
	}
	{
		differs := false
		for _, p0 := range maps1 {
			a, b := maps.Clone(p0), maps.Clone(p0)
			clear141(a)
			clear(b)
			differs = differs || !same([]any{a}, []any{b})
		}
		check("clear141", false, differs)
	}
	{
		differs := false
		for _, p0 := range floats {
			differs = differs || !same([]any{mathAbs142(p0)}, []any{math.Abs(p0)})
		}
		check("mathAbs142", true, differs)
	}
	{
		differs := false
		for _, p0 := range floats {
			differs = differs || !same([]any{mathAbs143(p0)}, []any{math.Abs(p0)})
		}
		check("mathAbs143", true, differs)
	}
	{
		differs := false
		for _, p0 := range floats {
			differs = differs || !same([]any{mathAbs144(p0)}, []any{math.Abs(p0)})
		}
		check("mathAbs144", true, differs)
	}
}
