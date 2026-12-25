package main

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
)

// Each function has one of the bodies in models/stdlib.toml, in their order.

func slicesContains1(p0 []string, p1 string) bool {
	for _, v0 := range p0 {
		if p1 == v0 {
			return true
		}
	}
	return false
}

func slicesContains2(p0 []string, p1 string) bool {
	for v0 := range p0 {
		if p1 == p0[v0] {
			return true
		}
	}
	return false
}

func slicesContains3(p0 []string, p1 string) bool {
	for v0 := range len(p0) {
		if p1 == p0[v0] {
			return true
		}
	}
	return false
}

func slicesContains4(p0 []string, p1 string) bool {
	for v0 := 0; v0 < len(p0); v0++ {
		if p1 == p0[v0] {
			return true
		}
	}
	return false
}

func slicesContains5(p0 []string, p1 string) bool {
	v0 := false
	for _, v1 := range p0 {
		if p1 == v1 {
			v0 = true
			break
		}
	}
	return v0
}

func slicesContains6(p0 []string, p1 string) bool {
	v0 := false
	for _, v1 := range p0 {
		if p1 == v1 {
			v0 = true
		}
	}
	return v0
}

func slicesContains7(p0 []string, p1 string) bool {
	if 0 == len(p0) {
		return false
	}
	for _, v0 := range p0 {
		if p1 == v0 {
			return true
		}
	}
	return false
}

func slicesContains8(p0 []string, p1 string) bool {
	for _, v0 := range p0 {
		if p1 == v0 {
			return false
		}
	}
	return true
}

func slicesContainsfunc9(p0 []string, p1 func(string) bool) bool {
	for _, v0 := range p0 {
		if p1(v0) {
			return true
		}
	}
	return false
}

func slicesIndex10(p0 []string, p1 string) int {
	for v0, v1 := range p0 {
		if p1 == v1 {
			return v0
		}
	}
	return -1
}

func slicesIndex11(p0 []string, p1 string) int {
	for v0 := range p0 {
		if p1 == p0[v0] {
			return v0
		}
	}
	return -1
}

func slicesIndex12(p0 []string, p1 string) int {
	for v0 := 0; v0 < len(p0); v0++ {
		if p1 == p0[v0] {
			return v0
		}
	}
	return -1
}

func slicesIndexfunc13(p0 []string, p1 func(string) bool) int {
	for v0, v1 := range p0 {
		if p1(v1) {
			return v0
		}
	}
	return -1
}

func slicesEqual14(p0 []string, p1 []string) bool {
	if len(p0) != len(p1) {
		return false
	}
	for v0 := range p0 {
		if p0[v0] != p1[v0] {
			return false
		}
	}
	return true
}

func slicesEqual15(p0 []string, p1 []string) bool {
	if len(p0) != len(p1) {
		return false
	}
	for v0, v1 := range p0 {
		if p1[v0] != v1 {
			return false
		}
	}
	return true
}

func slicesEqual16(p0 []string, p1 []string) bool {
	if len(p0) != len(p1) {
		return false
	}
	for v0 := range len(p0) {
		if p0[v0] != p1[v0] {
			return false
		}
	}
	return true
}

func slicesEqual17(p0 []string, p1 []string) bool {
	if len(p0) != len(p1) {
		return false
	}
	for v0 := 0; v0 < len(p0); v0++ {
		if p0[v0] != p1[v0] {
			return false
		}
	}
	return true
}

func slicesMax18(p0 []string) string {
	v0 := p0[0]
	for _, v1 := range p0 {
		if v0 < v1 {
			v0 = v1
		}
	}
	return v0
}

func slicesMax19(p0 []string) string {
	v0 := p0[0]
	for _, v1 := range p0[1:] {
		if v0 < v1 {
			v0 = v1
		}
	}
	return v0
}

func slicesMin20(p0 []string) string {
	v0 := p0[0]
	for _, v1 := range p0 {
		if v1 < v0 {
			v0 = v1
		}
	}
	return v0
}

func slicesMin21(p0 []string) string {
	v0 := p0[0]
	for _, v1 := range p0[1:] {
		if v1 < v0 {
			v0 = v1
		}
	}
	return v0
}

func slicesReverse22(p0 []string) {
	for v0, v1 := 0, len(p0)-1; v0 < v1; v0, v1 = v0+1, v1-1 {
		p0[v0], p0[v1] = p0[v1], p0[v0]
	}
}

func slicesReverse23(p0 []string) {
	for v0 := 0; v0 < (len(p0) / 2); v0++ {
		v1 := (len(p0) - 1) - v0
		p0[v0], p0[v1] = p0[v1], p0[v0]
	}
}

func slicesReverse24(p0 []string) {
	for v0 := range len(p0) / 2 {
		v1 := (len(p0) - 1) - v0
		p0[v0], p0[v1] = p0[v1], p0[v0]
	}
}

func slicesClone25(p0 []string) []string {
	if nil == p0 {
		return nil
	}
	v0 := make([]string, len(p0))
	copy(v0, p0)
	return v0
}

func slicesClone26(p0 []string) []string { v0 := make([]string, len(p0)); copy(v0, p0); return v0 }

func slicesClone27(p0 []string) []string { return append([]string{}, p0...) }

func slicesClone28(p0 []string) []string {
	v0 := make([]string, 0, len(p0))
	for _, v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesClone29(p0 []string) []string {
	v0 := make([]string, 0, len(p0))
	v0 = append(v0, p0...)
	return v0
}

func slicesClone30(p0 []string) []string { return append([]string(nil), p0...) }

func slicesClone31(p0 []string) []string {
	if 0 == len(p0) {
		return nil
	}
	v0 := make([]string, len(p0))
	copy(v0, p0)
	return v0
}

func slicesClone32(p0 []string) []string {
	if 0 == len(p0) {
		return nil
	}
	return append([]string(nil), p0...)
}

func slicesSorted33(p0 map[string]int) []string {
	if 0 == len(p0) {
		return nil
	}
	v0 := make([]string, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Strings(v0)
	return v0
}

func slicesSorted34(p0 map[int]int) []int {
	if 0 == len(p0) {
		return nil
	}
	v0 := make([]int, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Ints(v0)
	return v0
}

func slicesSorted35(p0 map[string]int) []string {
	if 0 == len(p0) {
		return nil
	}
	v0 := make([]string, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	slices.Sort(v0)
	return v0
}

func slicesSorted36(p0 map[string]int) []string {
	var v0 []string
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Strings(v0)
	return v0
}

func slicesSorted37(p0 map[int]int) []int {
	var v0 []int
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Ints(v0)
	return v0
}

func slicesSorted38(p0 map[string]int) []string {
	var v0 []string
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	slices.Sort(v0)
	return v0
}

func slicesSorted39(p0 map[string]int) []string {
	v0 := slices.Collect(maps.Keys(p0))
	slices.Sort(v0)
	return v0
}

func slicesSorted40(p0 map[string]int) []string {
	v0 := slices.Collect(maps.Keys(p0))
	sort.Strings(v0)
	return v0
}

func slicesSorted41(p0 map[string]int) []string {
	v0 := make([]string, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Strings(v0)
	return v0
}

func slicesSorted42(p0 map[int]int) []int {
	v0 := make([]int, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Ints(v0)
	return v0
}

func slicesSorted43(p0 map[string]int) []string {
	v0 := make([]string, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	slices.Sort(v0)
	return v0
}

func slicesSorted44(p0 map[string]int) []string {
	v0 := make([]string, 0)
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Strings(v0)
	return v0
}

func slicesSorted45(p0 map[string]int) []string {
	v0 := make([]string, 0)
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	slices.Sort(v0)
	return v0
}

func slicesSorted46(p0 map[string]int) []string {
	v0 := []string{}
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Strings(v0)
	return v0
}

func slicesSorted47(p0 map[int]int) []int {
	v0 := []int{}
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Ints(v0)
	return v0
}

func slicesSorted48(p0 map[string]int) []string {
	v0 := []string{}
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	slices.Sort(v0)
	return v0
}

func slicesSorted49(p0 map[string]int) []string {
	v0 := make([]string, len(p0))
	v1 := 0
	for v2 := range p0 {
		v0[v1] = v2
		v1++
	}
	sort.Strings(v0)
	return v0
}

func slicesSorted50(p0 map[int]int) []int {
	v0 := make([]int, len(p0))
	v1 := 0
	for v2 := range p0 {
		v0[v1] = v2
		v1++
	}
	sort.Ints(v0)
	return v0
}

func slicesSorted51(p0 map[string]int) []string {
	v0 := make([]string, len(p0))
	v1 := 0
	for v2 := range p0 {
		v0[v1] = v2
		v1++
	}
	slices.Sort(v0)
	return v0
}

func slicesSorted52(p0 map[string]int) []string {
	var v0 []string
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Slice(v0, func(v2, v3 int) bool { return v0[v2] < v0[v3] })
	return v0
}

func slicesSorted53(p0 map[string]int) []string {
	v0 := make([]string, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	sort.Slice(v0, func(v2, v3 int) bool { return v0[v2] < v0[v3] })
	return v0
}

func slicesCollect54(p0 map[string]int) []string {
	var v0 []string
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesCollect55(p0 map[string]int) []string {
	v0 := make([]string, 0, len(p0))
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesCollect56(p0 map[string]int) []string {
	v0 := make([]string, 0)
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesCollect57(p0 map[string]int) []string {
	v0 := []string{}
	for v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesCollect58(p0 map[string]int) []int {
	var v0 []int
	for _, v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesCollect59(p0 map[string]int) []int {
	v0 := make([]int, 0, len(p0))
	for _, v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesCollect60(p0 map[string]int) []int {
	v0 := make([]int, 0)
	for _, v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func slicesCollect61(p0 map[string]int) []int {
	v0 := []int{}
	for _, v1 := range p0 {
		v0 = append(v0, v1)
	}
	return v0
}

func mapsClone62(p0 map[string]int) map[string]int {
	if nil == p0 {
		return nil
	}
	v0 := make(map[string]int, len(p0))
	for v1, v2 := range p0 {
		v0[v1] = v2
	}
	return v0
}

func mapsClone63(p0 map[string]int) map[string]int {
	if 0 == len(p0) {
		return nil
	}
	v0 := make(map[string]int, len(p0))
	for v1, v2 := range p0 {
		v0[v1] = v2
	}
	return v0
}

func mapsCopy64(p0 map[string]int, p1 map[string]int) {
	for v0, v1 := range p1 {
		p0[v0] = v1
	}
}

func mapsEqual65(p0 map[string]int, p1 map[string]int) bool {
	if len(p0) != len(p1) {
		return false
	}
	for v0, v1 := range p0 {
		if v2, v3 := p1[v0]; !v3 || (v1 != v2) {
			return false
		}
	}
	return true
}

func mapsEqual66(p0 map[string]int, p1 map[string]int) bool {
	if len(p0) != len(p1) {
		return false
	}
	for v0, v1 := range p0 {
		v2, v3 := p1[v0]
		if !v3 || (v1 != v2) {
			return false
		}
	}
	return true
}

func mapsEqual67(p0 map[string]struct{}, p1 map[string]struct{}) bool {
	if len(p0) != len(p1) {
		return false
	}
	for v0 := range p0 {
		if _, v1 := p1[v0]; !v1 {
			return false
		}
	}
	return true
}

func stringsContainsfunc68(p0 string, p1 func(rune) bool) bool {
	for _, v0 := range p0 {
		if p1(v0) {
			return true
		}
	}
	return false
}

func stringsContainsrune69(p0 string, p1 rune) bool {
	for _, v0 := range p0 {
		if p1 == v0 {
			return true
		}
	}
	return false
}

func stringsContainsany70(p0 string, p1 string) bool {
	for _, v0 := range p0 {
		if strings.ContainsRune(p1, v0) {
			return true
		}
	}
	return false
}

func stringsIndexbyte71(p0 string, p1 byte) bool {
	for v0 := 0; v0 < len(p0); v0++ {
		if p1 == p0[v0] {
			return true
		}
	}
	return false
}

func stringsIndexbyte72(p0 string, p1 byte) bool {
	for v0 := range len(p0) {
		if p1 == p0[v0] {
			return true
		}
	}
	return false
}

func stringsContains73(p0 string, p1 string) bool {
	for v0 := 0; (v0 + len(p1)) <= len(p0); v0++ {
		if p1 == p0[v0:v0+len(p1)] {
			return true
		}
	}
	return false
}

func stringsContains74(p0 string, p1 string) bool {
	for v0 := 0; v0 <= (len(p0) - len(p1)); v0++ {
		if p1 == p0[v0:v0+len(p1)] {
			return true
		}
	}
	return false
}

func stringsContains75(p0 string, p1 string) bool {
	for v0 := range (len(p0) - len(p1)) + 1 {
		if p1 == p0[v0:v0+len(p1)] {
			return true
		}
	}
	return false
}

func stringsContains76(p0 string, p1 string) bool {
	if len(p0) < len(p1) {
		return false
	}
	for v0 := 0; v0 <= (len(p0) - len(p1)); v0++ {
		if p1 == p0[v0:v0+len(p1)] {
			return true
		}
	}
	return false
}

func stringsContains77(p0 string, p1 string) bool {
	for v0 := 0; v0 <= (len(p0) - len(p1)); v0++ {
		v1 := true
		for v2 := 0; v2 < len(p1); v2++ {
			if p0[v0+v2] != p1[v2] {
				v1 = false
				break
			}
		}
		if v1 {
			return true
		}
	}
	return false
}

func stringsContains78(p0 string, p1 string) bool {
	for v0 := 0; v0 <= (len(p0) - len(p1)); v0++ {
		v1 := true
		for v2 := range len(p1) {
			if p0[v0+v2] != p1[v2] {
				v1 = false
				break
			}
		}
		if v1 {
			return true
		}
	}
	return false
}

func stringsContains79(p0 string, p1 string) bool {
	for v0 := 0; (v0 + len(p1)) <= len(p0); v0++ {
		v1 := true
		for v2 := 0; v2 < len(p1); v2++ {
			if p0[v0+v2] != p1[v2] {
				v1 = false
				break
			}
		}
		if v1 {
			return true
		}
	}
	return false
}

func stringsContains80(p0 string, p1 string) bool { return 0 <= strings.Index(p0, p1) }

func stringsContains81(p0 string, p1 string) bool { return -1 != strings.Index(p0, p1) }

func stringsIndex82(p0 string, p1 string) int {
	for v0 := 0; (v0 + len(p1)) <= len(p0); v0++ {
		if p1 == p0[v0:v0+len(p1)] {
			return v0
		}
	}
	return -1
}

func stringsIndex83(p0 string, p1 string) int {
	for v0 := 0; v0 <= (len(p0) - len(p1)); v0++ {
		if p1 == p0[v0:v0+len(p1)] {
			return v0
		}
	}
	return -1
}

func stringsIndex84(p0 string, p1 string) int {
	for v0 := range (len(p0) - len(p1)) + 1 {
		if p1 == p0[v0:v0+len(p1)] {
			return v0
		}
	}
	return -1
}

func stringsHasprefix85(p0 string, p1 string) bool {
	return (len(p1) <= len(p0)) && (p1 == p0[:len(p1)])
}

func stringsHassuffix86(p0 string, p1 string) bool {
	return (len(p1) <= len(p0)) && (p1 == p0[len(p0)-len(p1):])
}

func stringsTrimprefix87(p0 string, p1 string) string {
	if strings.HasPrefix(p0, p1) {
		return p0[len(p1):]
	}
	return p0
}

func stringsTrimprefix88(p0 string, p1 string) string {
	if !strings.HasPrefix(p0, p1) {
		return p0
	}
	return p0[len(p1):]
}

func stringsTrimsuffix89(p0 string, p1 string) string {
	if strings.HasSuffix(p0, p1) {
		return p0[:len(p0)-len(p1)]
	}
	return p0
}

func stringsTrimsuffix90(p0 string, p1 string) string {
	if !strings.HasSuffix(p0, p1) {
		return p0
	}
	return p0[:len(p0)-len(p1)]
}

func stringsCutprefix91(p0 string, p1 string) (string, bool) {
	if strings.HasPrefix(p0, p1) {
		return p0[len(p1):], true
	}
	return p0, false
}

func stringsCutprefix92(p0 string, p1 string) (string, bool) {
	if !strings.HasPrefix(p0, p1) {
		return p0, false
	}
	return p0[len(p1):], true
}

func stringsCutsuffix93(p0 string, p1 string) (string, bool) {
	if strings.HasSuffix(p0, p1) {
		return p0[:len(p0)-len(p1)], true
	}
	return p0, false
}

func stringsCutsuffix94(p0 string, p1 string) (string, bool) {
	if !strings.HasSuffix(p0, p1) {
		return p0, false
	}
	return p0[:len(p0)-len(p1)], true
}

func stringsJoin95(p0 []string, p1 string) string {
	v0 := ""
	for v1, v2 := range p0 {
		if 0 < v1 {
			v0 += p1
		}
		v0 += v2
	}
	return v0
}

func stringsJoin96(p0 []string, p1 string) string {
	var v0 string
	for v1, v2 := range p0 {
		if 0 < v1 {
			v0 += p1
		}
		v0 += v2
	}
	return v0
}

func stringsJoin97(p0 []string, p1 string) string {
	var v0 strings.Builder
	for v1, v2 := range p0 {
		if 0 < v1 {
			v0.WriteString(p1)
		}
		v0.WriteString(v2)
	}
	return v0.String()
}

func stringsJoin98(p0 []string, p1 string) string {
	var v0 bytes.Buffer
	for v1, v2 := range p0 {
		if 0 < v1 {
			v0.WriteString(p1)
		}
		v0.WriteString(v2)
	}
	return v0.String()
}

func stringsJoin99(p0 []string, p1 string) string {
	v0 := ""
	for v1, v2 := range p0 {
		v0 += v2
		if v1 < (len(p0) - 1) {
			v0 += p1
		}
	}
	return v0
}

func stringsJoin100(p0 []string, p1 string) string {
	var v0 strings.Builder
	for v1, v2 := range p0 {
		v0.WriteString(v2)
		if v1 < (len(p0) - 1) {
			v0.WriteString(p1)
		}
	}
	return v0.String()
}

func stringsJoin101(p0 []string, p1 string) string {
	if 0 == len(p0) {
		return ""
	}
	v0 := p0[0]
	for v1 := 1; v1 < len(p0); v1++ {
		v0 += p1 + p0[v1]
	}
	return v0
}

func stringsJoin102(p0 []string, p1 string) string {
	if 0 == len(p0) {
		return ""
	}
	v0 := p0[0]
	for _, v1 := range p0[1:] {
		v0 += p1 + v1
	}
	return v0
}

func stringsJoin103(p0 []string, p1 string) string {
	if 0 == len(p0) {
		return ""
	}
	var v0 strings.Builder
	v0.WriteString(p0[0])
	for _, v1 := range p0[1:] {
		v0.WriteString(p1)
		v0.WriteString(v1)
	}
	return v0.String()
}

func strconvItoa104(p0 int) string { return fmt.Sprintf("%d", p0) }

func strconvItoa105(p0 int) string { return fmt.Sprint(p0) }

func strconvItoa106(p0 int) string {
	if p0 <= 0 {
		return "0"
	}
	var v0 [20]byte
	v1 := len(v0)
	for 0 < p0 {
		v1--
		v0[v1] = byte('0' + (p0 % 10))
		p0 /= 10
	}
	return string(v0[v1:])
}

func strconvItoa107(p0 int) string {
	if 0 == p0 {
		return "0"
	}
	var v0 [20]byte
	v1 := len(v0)
	for 0 < p0 {
		v1--
		v0[v1] = byte('0' + (p0 % 10))
		p0 /= 10
	}
	return string(v0[v1:])
}

func strconvItoa108(p0 int) string {
	if 0 == p0 {
		return "0"
	}
	var v0 [20]byte
	v1 := 19
	for 0 < p0 {
		v0[v1] = byte('0' + (p0 % 10))
		p0 /= 10
		v1--
	}
	return string(v0[v1+1:])
}

func cmpOr109(p0 string, p1 string) string {
	if "" != p0 {
		return p0
	}
	return p1
}

func cmpOr110(p0 string, p1 string) string {
	if "" == p0 {
		return p1
	}
	return p0
}

func cmpOr111(p0 int, p1 int) int {
	if 0 != p0 {
		return p0
	}
	return p1
}

func cmpOr112(p0 int, p1 int) int {
	if 0 == p0 {
		return p1
	}
	return p0
}

func cmpOr113(p0 *string, p1 *string) *string {
	if nil != p0 {
		return p0
	}
	return p1
}

func cmpOr114(p0 *string, p1 *string) *string {
	if nil == p0 {
		return p1
	}
	return p0
}

func cmpOr115(p0 error, p1 error) error {
	if nil != p0 {
		return p0
	}
	return p1
}

func cmpOr116(p0 error, p1 error) error {
	if nil == p0 {
		return p1
	}
	return p0
}

func cmpOr117(p0 string, p1 string, p2 string) string {
	if "" != p0 {
		return p0
	}
	if "" != p1 {
		return p1
	}
	return p2
}

func cmpOr118(p0 ...string) string {
	for _, v0 := range p0 {
		if "" != v0 {
			return v0
		}
	}
	return ""
}

func cmpOr119(p0 ...int) int {
	for _, v0 := range p0 {
		if 0 != v0 {
			return v0
		}
	}
	return 0
}

func cmpOr120(p0 ...error) error {
	for _, v0 := range p0 {
		if nil != v0 {
			return v0
		}
	}
	return nil
}

func cmpCompare121(p0 string, p1 string) int {
	if p0 < p1 {
		return -1
	}
	if p1 < p0 {
		return 1
	}
	return 0
}

func cmpCompare122(p0 string, p1 string) int {
	if p1 < p0 {
		return 1
	}
	if p0 < p1 {
		return -1
	}
	return 0
}

func cmpCompare123(p0 string, p1 string) int {
	if p0 == p1 {
		return 0
	}
	if p0 < p1 {
		return -1
	}
	return 1
}

func cmpCompare124(p0 string, p1 string) int {
	if p0 < p1 {
		return -1
	} else if p1 < p0 {
		return 1
	}
	return 0
}

func cmpCompare125(p0 string, p1 string) int {
	switch {
	case p0 < p1:
		return -1
	case p1 < p0:
		return 1
	default:
		return 0
	}
}

func cmpCompare126(p0 string, p1 string) int {
	switch {
	case p1 < p0:
		return 1
	case p0 < p1:
		return -1
	default:
		return 0
	}
}

func cmpCompare127(p0 string, p1 string) int {
	switch {
	case p0 < p1:
		return -1
	case p1 < p0:
		return 1
	}
	return 0
}

func min128(p0 string, p1 string) string {
	if p0 < p1 {
		return p0
	}
	return p1
}

func min129(p0 string, p1 string) string {
	if p0 <= p1 {
		return p0
	}
	return p1
}

func min130(p0 string, p1 string) string {
	if p1 < p0 {
		return p1
	}
	return p0
}

func min131(p0 string, p1 string) string {
	if p0 < p1 {
		return p0
	} else {
		return p1
	}
}

func min132(p0 string, p1 string) string {
	if p1 < p0 {
		return p1
	} else {
		return p0
	}
}

func max133(p0 string, p1 string) string {
	if p1 < p0 {
		return p0
	}
	return p1
}

func max134(p0 string, p1 string) string {
	if p1 <= p0 {
		return p0
	}
	return p1
}

func max135(p0 string, p1 string) string {
	if p0 < p1 {
		return p1
	}
	return p0
}

func max136(p0 string, p1 string) string {
	if p1 < p0 {
		return p0
	} else {
		return p1
	}
}

func max137(p0 string, p1 string) string {
	if p0 < p1 {
		return p1
	} else {
		return p0
	}
}

func clear138(p0 []int) {
	for v0 := range p0 {
		p0[v0] = 0
	}
}

func clear139(p0 []string) {
	for v0 := range p0 {
		p0[v0] = ""
	}
}

func clear140(p0 []error) {
	for v0 := range p0 {
		p0[v0] = nil
	}
}

func clear141(p0 map[string]int) {
	for v0 := range p0 {
		delete(p0, v0)
	}
}

func mathAbs142(p0 float64) float64 {
	if p0 < 0 {
		return -p0
	}
	return p0
}

func mathAbs143(p0 float64) float64 {
	if p0 < 0 {
		return -p0
	} else {
		return p0
	}
}

func mathAbs144(p0 float64) float64 {
	if 0 <= p0 {
		return p0
	}
	return -p0
}
