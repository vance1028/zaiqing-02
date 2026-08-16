package trace_test

import (
	"errors"
	"fmt"
	"testing"

	"zaiqing/internal/errs"
	"zaiqing/internal/trace"
)

// TestRunMarksTheWorkFinished is the plain statement of what running a piece of
// work through the board promises: when it comes back, nothing is in flight.
func TestRunMarksTheWorkFinished(t *testing.T) {
	board := trace.New()
	ran := false
	if err := board.Run("one", func() error {
		ran = true
		return nil
	}); err != nil {
		t.Fatalf("running one piece of work: %v", err)
	}
	if !ran {
		t.Fatalf("the work never ran")
	}
	if got := board.Live(); got != 0 {
		t.Errorf("%d piece(s) of work still in flight after the only one came back, want 0: "+
			"what Start hands back is the other half of it and has to be called",
			got)
	}
	if got := board.Done(); got != 1 {
		t.Errorf("%d piece(s) of work marked finished, want 1", got)
	}
	if got := board.Begun(); got != 1 {
		t.Errorf("%d piece(s) of work marked begun, want 1", got)
	}
	if !board.Idle() {
		t.Errorf("the board is not idle after the only piece of work came back")
	}
	if !board.Balanced() {
		t.Errorf("the board is not balanced: %d begun, %d finished, %d in flight",
			board.Begun(), board.Done(), board.Live())
	}
}

// TestRunOneAfterAnother is the sharpest statement of the bug this guards against:
// the count of work in flight has to come back down between pieces, or it climbs.
func TestRunOneAfterAnother(t *testing.T) {
	board := trace.New()
	for i := 1; i <= 6; i++ {
		what := fmt.Sprintf("piece-%d", i)
		if err := board.Run(what, func() error { return nil }); err != nil {
			t.Fatalf("running %s: %v", what, err)
		}
		if got := board.Live(); got != 0 {
			t.Fatalf("after %d piece(s) of work, %d still in flight, want 0", i, got)
		}
		if got := board.Done(); got != i {
			t.Fatalf("after %d piece(s) of work, %d marked finished", i, got)
		}
	}
	if got := board.Peak(); got != 1 {
		t.Errorf("the most work ever in flight at once was %d, want 1: "+
			"six pieces one after another are never in flight together", got)
	}
}

// TestRunMoreThanTheLimit states the reason the count matters: the room the board
// allows is what the next piece of work needs.
func TestRunMoreThanTheLimit(t *testing.T) {
	board := trace.New()
	n := board.Limit() * 3
	for i := 1; i <= n; i++ {
		what := fmt.Sprintf("piece-%d", i)
		if err := board.Run(what, func() error { return nil }); err != nil {
			t.Fatalf("running %s of %d: %v: a board whose count comes back down "+
				"has room for any number of pieces one after another", what, n, err)
		}
	}
	if got := board.Done(); got != n {
		t.Errorf("%d of %d piece(s) of work marked finished", got, n)
	}
}

// TestRunInsideRun states what nesting means: two pieces of work are in flight and
// then neither is.
func TestRunInsideRun(t *testing.T) {
	board := trace.New()
	inner := 0
	err := board.Run("outer", func() error {
		if got := board.Live(); got != 1 {
			t.Errorf("inside the outer piece of work, %d in flight, want 1", got)
		}
		return board.Run("inner", func() error {
			inner = board.Live()
			return nil
		})
	})
	if err != nil {
		t.Fatalf("running nested work: %v", err)
	}
	if inner != 2 {
		t.Errorf("inside the inner piece of work, %d in flight, want 2", inner)
	}
	if got := board.Live(); got != 0 {
		t.Errorf("%d piece(s) still in flight after both came back, want 0", got)
	}
	if got := board.Peak(); got != 2 {
		t.Errorf("the most in flight at once was %d, want 2", got)
	}
	if !board.Balanced() {
		t.Errorf("the board is not balanced after nested work")
	}
}

// TestRunOfWorkThatFails states that a piece of work that fails is still finished.
func TestRunOfWorkThatFails(t *testing.T) {
	board := trace.New()
	sentinel := errors.New("the work said no")
	err := board.Run("failing", func() error { return sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatalf("running failing work gave %v, want the work's own failure", err)
	}
	if got := board.Live(); got != 0 {
		t.Errorf("%d piece(s) still in flight after failing work, want 0", got)
	}
	if got := board.Done(); got != 1 {
		t.Errorf("%d piece(s) marked finished after failing work, want 1", got)
	}
	if !board.Balanced() {
		t.Errorf("the board is not balanced after failing work")
	}
}

// TestRunLeavesNothingOpen states the other way of reading the same fact: no span
// is left without an end.
func TestRunLeavesNothingOpen(t *testing.T) {
	board := trace.New()
	for i := 1; i <= 5; i++ {
		if err := board.Run(fmt.Sprintf("piece-%d", i), func() error { return nil }); err != nil {
			t.Fatalf("running piece %d: %v", i, err)
		}
	}
	if open := board.Open(); len(open) != 0 {
		names := make([]string, 0, len(open))
		for _, one := range open {
			names = append(names, one.What)
		}
		t.Errorf("%d piece(s) of work were never marked finished: %v", len(open), names)
	}
	if got := len(board.Finished()); got != 5 {
		t.Errorf("%d piece(s) of work were marked finished, want 5", got)
	}
	for _, one := range board.Spans() {
		if !one.Done() {
			t.Errorf("%q has no end", one.What)
		}
		if one.Ticks() <= 0 {
			t.Errorf("%q took %d tick(s), want more than none", one.What, one.Ticks())
		}
	}
}

// TestRunTheLongestPiece states that the board can say which piece took longest,
// which it can only do about pieces that ended.
func TestRunTheLongestPiece(t *testing.T) {
	board := trace.New()
	err := board.Run("outer", func() error {
		return board.Run("inner", func() error { return nil })
	})
	if err != nil {
		t.Fatalf("running nested work: %v", err)
	}
	longest, ok := board.Longest()
	if !ok {
		t.Fatalf("the board cannot say which piece of work took longest")
	}
	if longest.What != "outer" {
		t.Errorf("the longest piece of work is %q, want outer", longest.What)
	}
	if longest.Ticks() != 3 {
		t.Errorf("the outer piece of work took %d tick(s), want 3", longest.Ticks())
	}
}

// TestRunStartOnItsOwn states the contract of the two halves directly, without Run
// in the way.
func TestRunStartOnItsOwn(t *testing.T) {
	board := trace.New()
	stop := board.Start("by hand")
	if got := board.Live(); got != 1 {
		t.Errorf("after beginning one piece of work, %d in flight, want 1", got)
	}
	stop()
	if got := board.Live(); got != 0 {
		t.Errorf("after ending it, %d in flight, want 0", got)
	}
	// Calling it twice is harmless.
	stop()
	if got := board.Live(); got != 0 {
		t.Errorf("after ending it twice, %d in flight, want 0", got)
	}
	if got := board.Done(); got != 1 {
		t.Errorf("%d piece(s) marked finished after ending it twice, want 1", got)
	}
}

// TestRunOnASmallBoard states what the limit does, and that a board whose count
// comes back down never trips it.
func TestRunOnASmallBoard(t *testing.T) {
	board := trace.NewWithLimit(2)
	for i := 1; i <= 20; i++ {
		if err := board.Run(fmt.Sprintf("piece-%d", i), func() error { return nil }); err != nil {
			t.Fatalf("running piece %d on a board of two: %v", i, err)
		}
	}
	if got := board.Done(); got != 20 {
		t.Errorf("%d of 20 piece(s) marked finished", got)
	}

	// Two nested pieces fit; a third does not, and that refusal is a CONFLICT.
	err := board.Run("a", func() error {
		return board.Run("b", func() error {
			return board.Run("c", func() error { return nil })
		})
	})
	if errs.CodeOf(err) != errs.CodeConflict {
		t.Errorf("a third nested piece on a board of two gave %v (%s), want CONFLICT",
			err, errs.CodeOf(err))
	}
}

// TestRunResetEmptiesTheBoard states what resetting means.
func TestRunResetEmptiesTheBoard(t *testing.T) {
	board := trace.New()
	if err := board.Run("one", func() error { return nil }); err != nil {
		t.Fatalf("running one piece of work: %v", err)
	}
	board.Reset()
	if got := board.Begun(); got != 0 {
		t.Errorf("%d piece(s) begun after a reset, want 0", got)
	}
	if got := len(board.Spans()); got != 0 {
		t.Errorf("%d span(s) after a reset, want 0", got)
	}
	if !board.Balanced() {
		t.Errorf("a reset board is not balanced")
	}
}
