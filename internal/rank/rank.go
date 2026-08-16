// Package rank puts rows in order for the boards this ledger prints.
//
// Every board here is read worst first, and the way that is built is: sort the
// rows mildest first with one comparator, then turn the run around. Turning a run
// around in place walks only the first half of it and swaps each place with its
// partner from the other end: walking the whole run would swap every pair twice
// and hand back the order it started with. The middle place of an odd run has
// itself for a partner and is left alone.
package rank

import (
	"sort"
)

// Reverse turns a run of rows around in place.
//
// Only the first half is walked: a place and its partner are swapped once, so a
// run of five comes back as places 5 4 3 2 1 rather than back as it started.
func Reverse[T any](rows []T) {
	for i := 0; i < len(rows)/2; i++ {
		j := len(rows) - 1 - i
		rows[i], rows[j] = rows[j], rows[i]
	}
}

// Reversed hands back a turned-around copy, leaving the caller's run alone.
func Reversed[T any](rows []T) []T {
	out := make([]T, len(rows))
	copy(out, rows)
	Reverse(out)
	return out
}

// Worst sorts rows worst first: mildest first by the caller's comparator, then
// turned around.
//
// Building it this way keeps one comparator for both directions, which is why the
// turn has to be right.
func Worst[T any](rows []T, milder func(a, b T) bool) {
	sort.SliceStable(rows, func(i, j int) bool { return milder(rows[i], rows[j]) })
	Reverse(rows)
}

// Mildest sorts rows mildest first by the caller's comparator.
func Mildest[T any](rows []T, milder func(a, b T) bool) {
	sort.SliceStable(rows, func(i, j int) bool { return milder(rows[i], rows[j]) })
}

// Top hands back at most n rows off the front of a run.
func Top[T any](rows []T, n int) []T {
	if n < 0 {
		n = 0
	}
	if n > len(rows) {
		n = len(rows)
	}
	out := make([]T, n)
	copy(out, rows[:n])
	return out
}

// Ordered reports whether a run is already worst first by the comparator.
func Ordered[T any](rows []T, milder func(a, b T) bool) bool {
	for i := 1; i < len(rows); i++ {
		if milder(rows[i-1], rows[i]) {
			return false
		}
	}
	return true
}

// Head is the first row of a run, and whether there was one.
func Head[T any](rows []T) (T, bool) {
	var zero T
	if len(rows) == 0 {
		return zero, false
	}
	return rows[0], true
}

// Tail is the last row of a run, and whether there was one.
func Tail[T any](rows []T) (T, bool) {
	var zero T
	if len(rows) == 0 {
		return zero, false
	}
	return rows[len(rows)-1], true
}
