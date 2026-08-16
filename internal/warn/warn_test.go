package warn_test

import (
	"testing"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/scope"
	"zaiqing/internal/seed"
	"zaiqing/internal/warn"
)

// terms builds the terms the demonstration ledger is read with.
func terms(t *testing.T, countyID, eventID string) scope.Terms {
	t.Helper()
	return scope.Terms{
		CountyID: countyID,
		EventID:  eventID,
		Span:     scope.Back(seed.Now(), 30),
		Actor:    "test",
		Raw:      true,
	}
}

func TestRollOfTheDemonstrationLedger(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	roll, err := warn.New(st).Read(terms(t, "", ""))
	if err != nil {
		t.Fatalf("read the warning book: %v", err)
	}
	if roll.Warnings != 13 {
		t.Errorf("the book holds %d warning(s), want 13", roll.Warnings)
	}
	if roll.Live != 5 {
		t.Errorf("%d warning(s) are in force, want 5", roll.Live)
	}
	if roll.Lifted != 1 {
		t.Errorf("%d warning(s) were lifted early, want 1", roll.Lifted)
	}
	if roll.Backed != 10 {
		t.Errorf("%d warning(s) had a report behind them, want 10", roll.Backed)
	}
	if roll.Empty != 3 {
		t.Errorf("%d warning(s) expired with nothing behind them, want 3", roll.Empty)
	}
	if roll.Worst != "红色" {
		t.Errorf("the worst level in force is %q, want 红色", roll.Worst)
	}
	if roll.HitPermille != 769 {
		t.Errorf("the hit rate is %d per mille, want 769", roll.HitPermille)
	}
}

func TestRollByLevel(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	roll, err := warn.New(st).Read(terms(t, "", ""))
	if err != nil {
		t.Fatalf("read the warning book: %v", err)
	}
	if len(roll.ByLevel) != 4 {
		t.Fatalf("the breakdown holds %d level(s), want 4", len(roll.ByLevel))
	}
	want := []struct {
		name string
		n    int
		live int
	}{
		{"蓝色", 4, 0},
		{"黄色", 3, 1},
		{"橙色", 4, 2},
		{"红色", 2, 2},
	}
	for i, one := range want {
		got := roll.ByLevel[i]
		if got.Name != one.name || got.N != one.n || got.Live != one.live {
			t.Errorf("level %d reads %+v, want %s %d/%d", i, got, one.name, one.n, one.live)
		}
	}
}

// TestRollSevereIsWorstFirst is the statement a board built worst first has to
// meet: the red ones come before the yellow ones.
func TestRollSevereIsWorstFirst(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	roll, err := warn.New(st).Read(terms(t, "", ""))
	if err != nil {
		t.Fatalf("read the warning book: %v", err)
	}
	severe := roll.Severe()
	if len(severe) != 5 {
		t.Fatalf("%d warning(s) are in force, want 5", len(severe))
	}
	if severe[0].Level != string(model.LevelRed) {
		t.Errorf("the first warning in force is %s, want red: the board is read worst "+
			"first", severe[0].Level)
	}
	if severe[len(severe)-1].Level != string(model.LevelYellow) {
		t.Errorf("the last warning in force is %s, want yellow",
			severe[len(severe)-1].Level)
	}
	for i := 1; i < len(severe); i++ {
		if severe[i-1].LevelRank < severe[i].LevelRank {
			t.Fatalf("%s ranks below %s: the board is not worst first",
				severe[i-1].WarningID, severe[i].WarningID)
		}
	}
	want := []string{"W-0004", "W-0007", "W-0005", "W-0011", "W-0006"}
	for i := range want {
		if severe[i].WarningID != want[i] {
			t.Fatalf("the board reads %v, want %v", ids(severe), want)
		}
	}
}

// ids pulls the identifiers out of a board so a failure can print them.
func ids(rows []warn.Line) []string {
	out := make([]string, 0, len(rows))
	for _, one := range rows {
		out = append(out, one.WarningID)
	}
	return out
}

func TestRollUnbacked(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	roll, err := warn.New(st).Read(terms(t, "", ""))
	if err != nil {
		t.Fatalf("read the warning book: %v", err)
	}
	rows := roll.Unbacked()
	if len(rows) != 3 {
		t.Fatalf("%d warning(s) expired with nothing behind them, want 3: %v",
			len(rows), ids(rows))
	}
	for _, one := range rows {
		if one.Live || one.Backed {
			t.Errorf("%s is in the empty list but is %v/%v", one.WarningID, one.Live, one.Backed)
		}
	}
}

func TestRollOfOneCounty(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	roll, err := warn.New(st).Read(terms(t, "C-202", ""))
	if err != nil {
		t.Fatalf("read the warning book for C-202: %v", err)
	}
	if roll.Warnings != 2 {
		t.Errorf("C-202 has %d warning(s), want 2", roll.Warnings)
	}
	if roll.Live != 1 {
		t.Errorf("C-202 has %d warning(s) in force, want 1", roll.Live)
	}
}

func TestLiveOfACounty(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	svc := warn.New(st)
	one, err := svc.Live("C-201")
	if err != nil {
		t.Fatalf("read the warning in force for C-201: %v", err)
	}
	if one.ID != "W-0004" || one.Level != model.LevelRed {
		t.Errorf("C-201's warning in force is %+v, want W-0004 red", one)
	}
	if _, err := svc.Live("C-101"); err == nil {
		t.Errorf("C-101 has no warning in force but one was handed over")
	} else if got := errs.CodeOf(err); got != errs.CodeNoRows {
		t.Errorf("C-101 gave %s, want NO_ROWS", got)
	}
	if _, err := svc.Live("C-404"); err == nil {
		t.Errorf("a county that is not on the books handed over a warning")
	} else if got := errs.CodeOf(err); got != errs.CodeNotFound {
		t.Errorf("a missing county gave %s, want NOT_FOUND", got)
	}
}

func TestExpiringIsSoonestFirst(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	rows := warn.New(st).Expiring(48)
	if len(rows) == 0 {
		t.Fatalf("no warning stops within two days")
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1].UntilAt > rows[i].UntilAt {
			t.Fatalf("%s stops after %s: the list is not soonest first",
				rows[i-1].WarningID, rows[i].WarningID)
		}
	}
	if rows[0].WarningID != "W-0006" {
		t.Errorf("the warning that stops soonest is %s, want W-0006", rows[0].WarningID)
	}
	if got := len(warn.New(st).Expiring(0)); got != 0 {
		t.Errorf("%d warning(s) stop within no time at all, want 0", got)
	}
	if got := len(warn.New(st).Expiring(-5)); got != 0 {
		t.Errorf("a negative stretch gave %d warning(s), want 0", got)
	}
}

func TestLineHours(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration ledger: %v", err)
	}
	roll, err := warn.New(st).Read(terms(t, "C-201", ""))
	if err != nil {
		t.Fatalf("read the warning book for C-201: %v", err)
	}
	if len(roll.Lines) != 1 {
		t.Fatalf("C-201 has %d warning(s), want 1", len(roll.Lines))
	}
	one := roll.Lines[0]
	if one.Hours != 144 {
		t.Errorf("W-0004 was meant to run %d hour(s), want 144", one.Hours)
	}
	if one.IssuedAt != "2026-08-11 18:00" {
		t.Errorf("W-0004 went out at %q", one.IssuedAt)
	}
	if !one.Live {
		t.Errorf("W-0004 is not in force")
	}
	if !one.Backed {
		t.Errorf("W-0004 has nothing behind it")
	}
	if one.Level != string(model.LevelRed) || one.LevelRank != 4 {
		t.Errorf("W-0004 reads %s/%d", one.Level, one.LevelRank)
	}
	_ = time.Now
}
