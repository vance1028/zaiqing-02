package rank_test

import (
	"fmt"
	"testing"

	"zaiqing/internal/rank"
)

// milder is the comparator every board here reads with: smaller is milder.
func milder(a, b int) bool { return a < b }

// list prints a run so a failure says what came back.
func list[T any](rows []T) string {
	return fmt.Sprint(rows)
}

// TestTurnPutsTheRunTheOtherWayRound is the plain statement of what turning a run
// around promises: the first row becomes the last one.
func TestTurnPutsTheRunTheOtherWayRound(t *testing.T) {
	rows := []int{1, 2, 3, 4, 5}
	rank.Reverse(rows)
	want := []int{5, 4, 3, 2, 1}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("turning [1 2 3 4 5] around gave %s, want %s: "+
				"only the first half of the run may be walked, or every pair is "+
				"swapped twice and the run comes back as it started",
				list(rows), list(want))
		}
	}
}

// TestTurnOfEveryLength walks the lengths one by one, because an off-by-one in the
// walk shows up differently on odd and even runs.
func TestTurnOfEveryLength(t *testing.T) {
	for n := 0; n <= 12; n++ {
		rows := make([]int, n)
		for i := range rows {
			rows[i] = i + 1
		}
		rank.Reverse(rows)
		for i := 0; i < n; i++ {
			want := n - i
			if rows[i] != want {
				t.Errorf("a run of %d turned around holds %d at place %d, want %d (%s)",
					n, rows[i], i, want, list(rows))
				break
			}
		}
	}
}

// TestTurnIsNotIdentity is the sharpest statement of the bug this guards against:
// turning a run of more than one row around has to change it.
func TestTurnIsNotIdentity(t *testing.T) {
	for n := 2; n <= 9; n++ {
		rows := make([]int, n)
		before := make([]int, n)
		for i := range rows {
			rows[i] = i + 1
			before[i] = i + 1
		}
		rank.Reverse(rows)
		same := true
		for i := range rows {
			if rows[i] != before[i] {
				same = false
				break
			}
		}
		if same {
			t.Errorf("a run of %d came back in the order it started: %s", n, list(rows))
		}
	}
}

// TestTurnTwiceIsTheOriginal states the other half of the contract: turning a run
// around twice is the run.
func TestTurnTwiceIsTheOriginal(t *testing.T) {
	rows := []int{7, 1, 9, 3, 8, 2}
	want := []int{7, 1, 9, 3, 8, 2}
	rank.Reverse(rows)
	rank.Reverse(rows)
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("turning twice gave %s, want %s", list(rows), list(want))
		}
	}
}

// TestTurnKeepsTheMiddleOfAnOddRun says what the middle place is for.
func TestTurnKeepsTheMiddleOfAnOddRun(t *testing.T) {
	rows := []int{1, 2, 3, 4, 5, 6, 7}
	rank.Reverse(rows)
	if rows[3] != 4 {
		t.Errorf("the middle of a run of seven is %d, want 4", rows[3])
	}
	if rows[0] != 7 || rows[6] != 1 {
		t.Errorf("the ends of a run of seven are %d and %d, want 7 and 1 (%s)",
			rows[0], rows[6], list(rows))
	}
}

// TestTurnedLeavesTheCallersRunAlone states that the copying form does not touch
// what it was given.
func TestTurnedLeavesTheCallersRunAlone(t *testing.T) {
	rows := []int{1, 2, 3, 4}
	out := rank.Reversed(rows)
	if rows[0] != 1 || rows[3] != 4 {
		t.Errorf("the caller's run changed to %s", list(rows))
	}
	want := []int{4, 3, 2, 1}
	for i := range want {
		if out[i] != want[i] {
			t.Fatalf("the copy is %s, want %s", list(out), list(want))
		}
	}
}

// TestWorstSortsWorstFirst is the statement every board in the ledger depends on.
func TestWorstSortsWorstFirst(t *testing.T) {
	rows := []int{30, 10, 50, 20, 40}
	rank.Worst(rows, milder)
	want := []int{50, 40, 30, 20, 10}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("worst first gave %s, want %s: the sort is mildest first and "+
				"the run is then turned around, so a turn that does nothing hands "+
				"back the mildest first", list(rows), list(want))
		}
	}
}

// TestWorstOfALongRun does the same over a longer run, where a bad walk is easier
// to see.
func TestWorstOfALongRun(t *testing.T) {
	rows := make([]int, 0, 40)
	for i := 1; i <= 40; i++ {
		rows = append(rows, i*3)
	}
	rank.Worst(rows, milder)
	if rows[0] != 120 {
		t.Errorf("the worst of forty rows is %d, want 120", rows[0])
	}
	if rows[39] != 3 {
		t.Errorf("the mildest of forty rows is %d, want 3", rows[39])
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1] < rows[i] {
			t.Fatalf("row %d (%d) is milder than row %d (%d): the run is not worst first",
				i-1, rows[i-1], i, rows[i])
		}
	}
}

// TestWorstIsNotMildest states that the two directions are two directions.
func TestWorstIsNotMildest(t *testing.T) {
	worst := []int{30, 10, 50, 20, 40}
	mildest := []int{30, 10, 50, 20, 40}
	rank.Worst(worst, milder)
	rank.Mildest(mildest, milder)
	if worst[0] == mildest[0] && worst[len(worst)-1] == mildest[len(mildest)-1] {
		t.Fatalf("worst first and mildest first came back the same: %s and %s",
			list(worst), list(mildest))
	}
	if worst[0] != 50 {
		t.Errorf("worst first starts at %d, want 50", worst[0])
	}
	if mildest[0] != 10 {
		t.Errorf("mildest first starts at %d, want 10", mildest[0])
	}
}

// TestWorstKeepsTiesInTheOrderTheyCame states that the sort is stable and that the
// turn does not undo that.
func TestWorstKeepsTiesInTheOrderTheyCame(t *testing.T) {
	type row struct {
		Loss int
		ID   string
	}
	rows := []row{
		{Loss: 10, ID: "a"}, {Loss: 30, ID: "b"}, {Loss: 10, ID: "c"},
		{Loss: 30, ID: "d"}, {Loss: 20, ID: "e"},
	}
	// The comparator falls back on the identifier the other way round, which is
	// how every board in the ledger breaks a tie: after the turn the identifiers
	// read forwards again.
	rank.Worst(rows, func(a, b row) bool {
		if a.Loss != b.Loss {
			return a.Loss < b.Loss
		}
		return a.ID > b.ID
	})
	want := []string{"b", "d", "e", "a", "c"}
	for i := range want {
		if rows[i].ID != want[i] {
			t.Fatalf("worst first gave %v, want the identifiers %v", rows, want)
		}
	}
}

// TestWorstOfNothing and its friends state the edges.
func TestWorstOfNothing(t *testing.T) {
	var none []int
	rank.Reverse(none)
	rank.Worst(none, milder)
	if len(none) != 0 {
		t.Errorf("turning nothing around gave %d row(s)", len(none))
	}
	one := []int{5}
	rank.Reverse(one)
	if len(one) != 1 || one[0] != 5 {
		t.Errorf("turning one row around gave %s", list(one))
	}
	two := []int{1, 2}
	rank.Reverse(two)
	if two[0] != 2 || two[1] != 1 {
		t.Errorf("turning two rows around gave %s, want [2 1]", list(two))
	}
}

// TestOrderedAgreesWithWorst states that the ledger's own check of a board agrees
// with the sort that built it.
func TestOrderedAgreesWithWorst(t *testing.T) {
	rows := []int{30, 10, 50, 20, 40}
	rank.Worst(rows, milder)
	if !rank.Ordered(rows, milder) {
		t.Errorf("a run sorted worst first is not reported worst first: %s", list(rows))
	}
	rank.Mildest(rows, milder)
	if rank.Ordered(rows, milder) {
		t.Errorf("a run sorted mildest first is reported worst first: %s", list(rows))
	}
}

// TestHeadAndTailAfterTheTurn states the two ends after a turn.
func TestHeadAndTailAfterTheTurn(t *testing.T) {
	rows := []int{4, 8, 1, 9, 2}
	rank.Worst(rows, milder)
	head, ok := rank.Head(rows)
	if !ok || head != 9 {
		t.Errorf("the head of the board is %d (found %v), want 9", head, ok)
	}
	tail, ok := rank.Tail(rows)
	if !ok || tail != 1 {
		t.Errorf("the tail of the board is %d (found %v), want 1", tail, ok)
	}
	if _, ok := rank.Head([]int{}); ok {
		t.Errorf("an empty board reported a head")
	}
}

// TestTopTakesOffTheFront states what taking the first few rows means once the
// board is worst first.
func TestTopTakesOffTheFront(t *testing.T) {
	rows := []int{30, 10, 50, 20, 40}
	rank.Worst(rows, milder)
	top := rank.Top(rows, 3)
	want := []int{50, 40, 30}
	if len(top) != 3 {
		t.Fatalf("the top three is %d row(s): %s", len(top), list(top))
	}
	for i := range want {
		if top[i] != want[i] {
			t.Fatalf("the top three is %s, want %s", list(top), list(want))
		}
	}
	if len(rank.Top(rows, 99)) != len(rows) {
		t.Errorf("asking for more rows than there are gave %d", len(rank.Top(rows, 99)))
	}
	if len(rank.Top(rows, -1)) != 0 {
		t.Errorf("asking for a negative number of rows gave rows")
	}
}
