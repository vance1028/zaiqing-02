package fan_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/fan"
	"zaiqing/internal/model"
	"zaiqing/internal/scope"
	"zaiqing/internal/store"
)

// promptly is how long one whole-area sweep may take. Everything is in memory, so a
// sweep that has not come back in this long is not slow, it is stuck.
const promptly = 3 * time.Second

// mustReturn runs one sweep and fails the test if it does not come back.
//
// A sweep is a handful of map reads per county, so waiting whole seconds for one
// means it is never coming back. A test that simply waited would hang the whole run
// instead of saying so.
func mustReturn(t *testing.T, what string, call func() (fan.Sweep, error)) (fan.Sweep, error) {
	t.Helper()
	type answer struct {
		sweep fan.Sweep
		err   error
	}
	done := make(chan answer, 1)
	go func() {
		sweep, err := call()
		done <- answer{sweep: sweep, err: err}
	}()
	select {
	case got := <-done:
		return got.sweep, got.err
	case <-time.After(promptly):
		t.Fatalf("%s did not come back within %s: the sweep is stuck, not slow - "+
			"the caller reads one piece per county, so every county has to send one",
			what, promptly)
		return fan.Sweep{}, nil
	}
}

// now is the instant these books are pinned to.
func now() time.Time { return model.At(2026, time.August, 16, 18, 0) }

// books builds a small ledger of its own: some counties report, some do not.
func books(t *testing.T, reporting, quiet int) *store.Store {
	t.Helper()
	st := store.New(now())
	if err := st.PutEvent(model.Event{
		ID: "E-01", Hazard: model.HazardFlood, Name: "八月洪涝",
		OnsetAt: model.At(2026, time.August, 9, 6, 0),
	}); err != nil {
		t.Fatalf("put an event: %v", err)
	}
	for i := 0; i < reporting+quiet; i++ {
		id := fmt.Sprintf("C-%03d", i+1)
		if err := st.PutCounty(model.County{
			ID: id, Name: id + "县", Prefecture: "东川",
			People: 100000, Farmland: 50000,
		}); err != nil {
			t.Fatalf("put %s: %v", id, err)
		}
		if i >= reporting {
			continue
		}
		if err := st.PutReport(model.Report{
			ID: fmt.Sprintf("R-%04d", i+1), EventID: "E-01", CountyID: id,
			FiledAt: model.At(2026, time.August, 10, 9, 0), Actor: "应急",
			Affected: 1000 * (i + 1), Moved: 100 * (i + 1), Dead: 1,
			HousesDown: 10, CropArea: 500, LossYuan: int64(100000 * (i + 1)),
		}); err != nil {
			t.Fatalf("put a report for %s: %v", id, err)
		}
	}
	return st
}

// held builds a context carrying the terms of a whole-area query.
func held(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	ctx, cancel, err := scope.Of(context.Background(), "", "",
		scope.Back(now(), 30), "test", true)
	if err != nil {
		t.Fatalf("build the terms of a query: %v", err)
	}
	return ctx, cancel
}

// TestPassComesBackWhenACountyReportedNothing is the plain statement of what a
// sweep promises: it comes back, whatever the counties had to say.
func TestPassComesBackWhenACountyReportedNothing(t *testing.T) {
	svc := fan.New(books(t, 3, 1))
	ctx, cancel := held(t)
	defer cancel()

	sweep, err := mustReturn(t, "a sweep with one quiet county", func() (fan.Sweep, error) {
		return svc.Run(ctx)
	})
	if err != nil {
		t.Fatalf("sweeping four counties: %v", err)
	}
	if sweep.Counties != 4 {
		t.Errorf("the sweep covered %d county(s), want 4", sweep.Counties)
	}
	if len(sweep.Pieces) != 4 {
		t.Fatalf("the sweep came back with %d piece(s), want 4", len(sweep.Pieces))
	}
	if sweep.Reporting != 3 {
		t.Errorf("%d county(s) reported, want 3", sweep.Reporting)
	}
	if sweep.Quiet != 1 {
		t.Errorf("%d county(s) reported nothing, want 1", sweep.Quiet)
	}
	if !sweep.Named {
		t.Errorf("not every piece came back carrying its county: %v", sweep.Pieces)
	}
}

// TestPassWhenEveryCountyReportedNothing is the sharpest statement of the bug this
// guards against: a whole area with nothing to report is still a whole area's worth
// of pieces.
func TestPassWhenEveryCountyReportedNothing(t *testing.T) {
	svc := fan.New(books(t, 0, 5))
	ctx, cancel := held(t)
	defer cancel()

	sweep, err := mustReturn(t, "a sweep where nobody reported", func() (fan.Sweep, error) {
		return svc.Run(ctx)
	})
	if err != nil {
		t.Fatalf("sweeping five quiet counties: %v", err)
	}
	if len(sweep.Pieces) != 5 {
		t.Fatalf("the sweep came back with %d piece(s), want 5", len(sweep.Pieces))
	}
	if sweep.Quiet != 5 {
		t.Errorf("%d county(s) reported nothing, want 5", sweep.Quiet)
	}
	if sweep.Reporting != 0 {
		t.Errorf("%d county(s) reported, want 0", sweep.Reporting)
	}
	if sweep.Reports != 0 || sweep.Affected != 0 || sweep.LossYuan != 0 {
		t.Errorf("a sweep of five quiet counties added up to %+v", sweep)
	}
	if !sweep.Named {
		t.Errorf("not every piece came back carrying its county")
	}
}

// TestPassOverEveryMixture walks the mixtures one by one, because a sweep that
// depends on how many counties are quiet is a sweep that is counting wrong.
func TestPassOverEveryMixture(t *testing.T) {
	for quiet := 0; quiet <= 6; quiet++ {
		reporting := 6 - quiet
		svc := fan.New(books(t, reporting, quiet))
		ctx, cancel := held(t)
		what := fmt.Sprintf("a sweep of %d reporting and %d quiet county(s)",
			reporting, quiet)
		sweep, err := mustReturn(t, what, func() (fan.Sweep, error) {
			return svc.Run(ctx)
		})
		cancel()
		if err != nil {
			t.Errorf("%s: %v", what, err)
			continue
		}
		if len(sweep.Pieces) != 6 {
			t.Errorf("%s came back with %d piece(s), want 6", what, len(sweep.Pieces))
		}
		if sweep.Quiet != quiet {
			t.Errorf("%s reports %d quiet, want %d", what, sweep.Quiet, quiet)
		}
		if sweep.Reporting != reporting {
			t.Errorf("%s reports %d reporting, want %d", what, sweep.Reporting, reporting)
		}
	}
}

// TestPassOfAWholeQuietArea does the same over a long run, where one missing piece
// is easy to lose.
func TestPassOfAWholeQuietArea(t *testing.T) {
	svc := fan.New(books(t, 2, 30))
	ctx, cancel := held(t)
	defer cancel()

	sweep, err := mustReturn(t, "a sweep of thirty-two counties", func() (fan.Sweep, error) {
		return svc.Run(ctx)
	})
	if err != nil {
		t.Fatalf("sweeping thirty-two counties: %v", err)
	}
	if len(sweep.Pieces) != 32 {
		t.Fatalf("the sweep came back with %d piece(s), want 32", len(sweep.Pieces))
	}
	if sweep.Quiet != 30 {
		t.Errorf("%d county(s) reported nothing, want 30", sweep.Quiet)
	}
	seen := map[string]int{}
	for _, one := range sweep.Pieces {
		seen[one.CountyID]++
	}
	if len(seen) != 32 {
		t.Errorf("the sweep came back with %d distinct county(s), want 32", len(seen))
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("%s came back %d time(s), want once", id, n)
		}
	}
}

// TestPassOneAfterAnother states that a sweep can be run again and again.
func TestPassOneAfterAnother(t *testing.T) {
	svc := fan.New(books(t, 2, 3))
	for i := 1; i <= 8; i++ {
		ctx, cancel := held(t)
		what := fmt.Sprintf("sweep %d of 8", i)
		sweep, err := mustReturn(t, what, func() (fan.Sweep, error) {
			return svc.Run(ctx)
		})
		cancel()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if len(sweep.Pieces) != 5 {
			t.Fatalf("%s came back with %d piece(s), want 5", what, len(sweep.Pieces))
		}
	}
}

// TestPassKeepsThePiecesInOrder states that a sweep hands its pieces back by
// county, however the goroutines happened to finish.
func TestPassKeepsThePiecesInOrder(t *testing.T) {
	svc := fan.New(books(t, 4, 4))
	ctx, cancel := held(t)
	defer cancel()

	sweep, err := mustReturn(t, "a sweep of eight counties", func() (fan.Sweep, error) {
		return svc.Run(ctx)
	})
	if err != nil {
		t.Fatalf("sweeping eight counties: %v", err)
	}
	for i := 1; i < len(sweep.Pieces); i++ {
		if sweep.Pieces[i-1].CountyID >= sweep.Pieces[i].CountyID {
			t.Fatalf("the pieces came back out of order: %s then %s",
				sweep.Pieces[i-1].CountyID, sweep.Pieces[i].CountyID)
		}
	}
}

// TestPassAddsThePiecesUp states the totals, which can only be right if every piece
// arrived.
func TestPassAddsThePiecesUp(t *testing.T) {
	svc := fan.New(books(t, 4, 2))
	ctx, cancel := held(t)
	defer cancel()

	sweep, err := mustReturn(t, "a sweep of six counties", func() (fan.Sweep, error) {
		return svc.Run(ctx)
	})
	if err != nil {
		t.Fatalf("sweeping six counties: %v", err)
	}
	// The four reporting counties were given 1000, 2000, 3000 and 4000 affected.
	if sweep.Affected != 10000 {
		t.Errorf("the sweep adds up to %d affected, want 10000", sweep.Affected)
	}
	if sweep.Moved != 1000 {
		t.Errorf("the sweep adds up to %d moved, want 1000", sweep.Moved)
	}
	if sweep.Reports != 4 {
		t.Errorf("the sweep adds up to %d report(s), want 4", sweep.Reports)
	}
	if sweep.LossYuan != 1000000 {
		t.Errorf("the sweep adds up to %d yuan, want 1000000", sweep.LossYuan)
	}
	if sweep.Toll != 4 {
		t.Errorf("the sweep adds up to a toll of %d, want 4", sweep.Toll)
	}
}

// TestPassOfOneCounty states that narrowing the terms to one county still works,
// including when that county reported nothing.
func TestPassOfOneCounty(t *testing.T) {
	st := books(t, 2, 2)
	svc := fan.New(st)
	for _, id := range []string{"C-001", "C-003"} {
		ctx, cancel, err := scope.Of(context.Background(), id, "",
			scope.Back(now(), 30), "test", true)
		if err != nil {
			t.Fatalf("build the terms for %s: %v", id, err)
		}
		sweep, runErr := mustReturn(t, "a sweep of "+id, func() (fan.Sweep, error) {
			return svc.Run(ctx)
		})
		cancel()
		if runErr != nil {
			t.Errorf("sweeping %s: %v", id, runErr)
			continue
		}
		if len(sweep.Pieces) != 1 {
			t.Errorf("a sweep of %s came back with %d piece(s), want 1",
				id, len(sweep.Pieces))
		}
	}
}

// TestPassSilentAndUnchecked states the two lists a sweep hands out about the
// counties that said nothing.
func TestPassSilentAndUnchecked(t *testing.T) {
	st := books(t, 2, 3)
	if err := st.MarkChecked("C-003"); err != nil {
		t.Fatalf("mark C-003 checked: %v", err)
	}
	svc := fan.New(st)
	ctx, cancel := held(t)
	defer cancel()

	sweep, err := mustReturn(t, "a sweep of five counties", func() (fan.Sweep, error) {
		return svc.Run(ctx)
	})
	if err != nil {
		t.Fatalf("sweeping five counties: %v", err)
	}
	if got := len(sweep.Silent()); got != 3 {
		t.Errorf("%d county(s) said nothing, want 3", got)
	}
	if got := len(sweep.Unchecked()); got != 2 {
		t.Errorf("%d county(s) said nothing and nobody has been to, want 2", got)
	}
	if got := len(sweep.Busiest()); got != 2 {
		t.Errorf("%d county(s) reported, want 2", got)
	}
}

// TestPassRefusals states the edges: no terms at all, and a county that is not on
// the books.
func TestPassRefusals(t *testing.T) {
	svc := fan.New(books(t, 1, 1))

	if _, err := svc.Run(context.Background()); err == nil {
		t.Errorf("a sweep with no terms was allowed")
	} else if got := errs.CodeOf(err); got != errs.CodeNoScope {
		t.Errorf("a sweep with no terms gave %s, want NO_SCOPE", got)
	}

	ctx, cancel, err := scope.Of(context.Background(), "C-404", "",
		scope.Back(now(), 30), "test", true)
	if err != nil {
		t.Fatalf("build the terms for a county that is not on the books: %v", err)
	}
	defer cancel()
	if _, err := svc.Run(ctx); err == nil {
		t.Errorf("a sweep of a county that is not on the books was allowed")
	} else if got := errs.CodeOf(err); got != errs.CodeNotFound {
		t.Errorf("a sweep of a county that is not on the books gave %s, want NOT_FOUND", got)
	}
}

// TestPassTotal states the shortest form of the same statement.
func TestPassTotal(t *testing.T) {
	svc := fan.New(books(t, 3, 4))
	ctx, cancel := held(t)
	defer cancel()

	type answer struct {
		total int64
		err   error
	}
	done := make(chan answer, 1)
	go func() {
		total, err := svc.Total(ctx)
		done <- answer{total: total, err: err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatalf("totalling a sweep of seven counties: %v", got.err)
		}
		if got.total != 600000 {
			t.Errorf("the total is %d yuan, want 600000", got.total)
		}
	case <-time.After(promptly):
		t.Fatalf("totalling a sweep of seven counties did not come back within %s: "+
			"the sweep is stuck, not slow", promptly)
	}
}
