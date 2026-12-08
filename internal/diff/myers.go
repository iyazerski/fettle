package diff

import (
	"slices"
	"time"
)

type diffTag uint8

const (
	tagEqual diffTag = iota
	tagDelete
	tagInsert
)

type diffOp[T comparable] struct {
	tag   diffTag
	value T
}

// diffSlices runs Myers O((N+M)*D) diff with common prefix/suffix stripping and a deadline fallback.
func diffSlices[T comparable](a, b []T, timeout time.Duration) []diffOp[T] {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	aRem := a[prefix:]
	bRem := b[prefix:]
	suffix := 0
	for suffix < len(aRem) && suffix < len(bRem) && aRem[len(aRem)-1-suffix] == bRem[len(bRem)-1-suffix] {
		suffix++
	}
	aMid := aRem[:len(aRem)-suffix]
	bMid := bRem[:len(bRem)-suffix]

	out := make([]diffOp[T], 0, len(a)+len(b))
	for _, v := range a[:prefix] {
		out = append(out, diffOp[T]{tag: tagEqual, value: v})
	}
	if len(aMid) > 0 || len(bMid) > 0 {
		mid := myers(aMid, bMid, time.Now().Add(timeout))
		out = append(out, mid...)
	}
	for _, v := range aRem[len(aRem)-suffix:] {
		out = append(out, diffOp[T]{tag: tagEqual, value: v})
	}
	shiftRight(out)
	return out
}

// shiftRight slides pure insert/delete runs right when the next equal token matches
// the run's first token, keeping leading spaces outside insertions ("to {+the +}store").
func shiftRight[T comparable](ops []diffOp[T]) {
	for i := 0; i < len(ops); {
		tag := ops[i].tag
		if tag == tagEqual {
			i++
			continue
		}
		j := i + 1
		for j < len(ops) && ops[j].tag == tag {
			j++
		}
		for j < len(ops) && ops[j].tag == tagEqual && ops[i].value == ops[j].value {
			ops[i].tag = tagEqual
			ops[j].tag = tag
			i++
			j++
		}
		i = j
	}
}

func myers[T comparable](a, b []T, deadline time.Time) []diffOp[T] {
	n, m := len(a), len(b)
	if n == 0 {
		out := make([]diffOp[T], m)
		for i, v := range b {
			out[i] = diffOp[T]{tag: tagInsert, value: v}
		}
		return out
	}
	if m == 0 {
		out := make([]diffOp[T], n)
		for i, v := range a {
			out[i] = diffOp[T]{tag: tagDelete, value: v}
		}
		return out
	}

	maxD := n + m
	offset := maxD
	v := make([]int, 2*maxD+1)
	var trace [][]int

	for d := 0; d <= maxD; d++ {
		if d&63 == 63 && time.Now().After(deadline) {
			// Fallback: replace all remaining tokens.
			out := make([]diffOp[T], 0, n+m)
			for _, x := range a {
				out = append(out, diffOp[T]{tag: tagDelete, value: x})
			}
			for _, y := range b {
				out = append(out, diffOp[T]{tag: tagInsert, value: y})
			}
			return out
		}
		snap := make([]int, 2*d+1)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			snap[k+d] = x
			if x >= n && y >= m {
				trace = append(trace, snap)
				return backtrack(a, b, trace)
			}
		}
		trace = append(trace, snap)
	}
	return nil
}

func backtrack[T comparable](a, b []T, trace [][]int) []diffOp[T] {
	x, y := len(a), len(b)
	var rev []diffOp[T]
	for d := range slices.Backward(trace) {
		k := x - y
		var prevK int
		if d == 0 {
			for x > 0 && y > 0 {
				x--
				y--
				rev = append(rev, diffOp[T]{tag: tagEqual, value: a[x]})
			}
			break
		}
		prev := trace[d-1]
		getPrev := func(kk int) int {
			return prev[kk+(d-1)]
		}
		if k == -d || (k != d && getPrev(k-1) < getPrev(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := getPrev(prevK)
		prevY := prevX - prevK

		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, diffOp[T]{tag: tagEqual, value: a[x]})
		}
		if x == prevX {
			y--
			rev = append(rev, diffOp[T]{tag: tagInsert, value: b[y]})
		} else {
			x--
			rev = append(rev, diffOp[T]{tag: tagDelete, value: a[x]})
		}
	}
	slices.Reverse(rev)
	return rev
}
