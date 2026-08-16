package report_test

import (
	"context"
	"testing"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/fan"
	"zaiqing/internal/report"
	"zaiqing/internal/scope"
	"zaiqing/internal/seed"
)

// service builds a report service over the demonstration ledger.
func service(t *testing.T) *report.Service {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	return report.New(st)
}

// promptly is how long one report may take to come back. Everything the ledger
// reads is in memory, so a report that has not come back in this long is not slow,
// it is stuck.
const promptly = 3 * time.Second

// mustReturn runs one report and fails the test if it does not come back.
//
// Several of the boards here work every county out at once, so a report that never
// comes back would hang the whole run instead of saying so. Waiting with a limit
// turns that into one plain failure on the test that asked.
func mustReturn[T any](t *testing.T, what string, call func() (T, error)) (T, error) {
	t.Helper()
	type answer struct {
		out T
		err error
	}
	done := make(chan answer, 1)
	go func() {
		out, err := call()
		done <- answer{out: out, err: err}
	}()
	select {
	case got := <-done:
		return got.out, got.err
	case <-time.After(promptly):
		var zero T
		t.Fatalf("%s did not come back within %s: the report is stuck, not slow",
			what, promptly)
		return zero, nil
	}
}

// held builds a context carrying the terms of a query.
func held(t *testing.T, countyID, eventID string, days int) context.Context {
	t.Helper()
	ctx, cancel, err := scope.Of(context.Background(), countyID, eventID,
		scope.Back(seed.Now(), days), "test", true)
	if err != nil {
		t.Fatalf("build the terms of a query: %v", err)
	}
	t.Cleanup(cancel)
	return ctx
}

func TestOverviewOfTheWholeArea(t *testing.T) {
	svc, ctx := service(t), held(t, "", "", 30)
	out, err := mustReturn(t, "the overview of the whole area",
		func() (report.Overview, error) { return svc.Overview(ctx) })
	if err != nil {
		t.Fatalf("the overview: %v", err)
	}
	cases := []struct {
		what string
		got  int
		want int
	}{
		{"counties", out.Counties, 14},
		{"events", out.Events, 7},
		{"open events", out.OpenEvents, 5},
		{"reports", out.Reports, 19},
		{"reporting counties", out.Reporting, 12},
		{"quiet counties", out.Quiet, 2},
		{"affected", out.Affected, 269700},
		{"moved", out.Moved, 61050},
		{"toll", out.Toll, 29},
		{"houses down", out.HousesDown, 1505},
		{"warnings", out.Warnings, 13},
		{"live warnings", out.LiveWarnings, 5},
		{"shelters", out.Shelters, 11},
		{"beds", out.Beds, 38300},
		{"staying", out.Staying, 32990},
		{"checked counties", out.Checked, 4},
		{"counties with something found", out.Hit, 3},
		{"counties found clear", out.Clear, 1},
		{"unvisited counties", out.Unvisited, 10},
		{"refusals", out.Refusals, 1},
		{"refusal kinds", out.RefusalKinds, 1},
		{"counties short of beds", out.Short, 9},
	}
	for _, one := range cases {
		if one.got != one.want {
			t.Errorf("the overview holds %d %s, want %d", one.got, one.what, one.want)
		}
	}
	if out.CropArea != 702600 {
		t.Errorf("the overview holds %d are of cropland, want 702600", out.CropArea)
	}
	if out.LossYuan != 479240000 {
		t.Errorf("the overview holds %d yuan, want 479240000", out.LossYuan)
	}
	if out.ShelterFillPermille != 861 {
		t.Errorf("the shelters are %d per mille full, want 861", out.ShelterFillPermille)
	}
	if out.WorstLevel != "红色" {
		t.Errorf("the worst level in force is %q, want 红色", out.WorstLevel)
	}
	if out.Label != "全域 2026-07-18~2026-08-17" {
		t.Errorf("the overview is labelled %q", out.Label)
	}
}

func TestOverviewOfOneCounty(t *testing.T) {
	svc, ctx := service(t), held(t, "C-101", "", 30)
	out, err := mustReturn(t, "the overview of C-101",
		func() (report.Overview, error) { return svc.Overview(ctx) })
	if err != nil {
		t.Fatalf("the overview of C-101: %v", err)
	}
	if out.Reports != 2 || out.Reporting != 1 || out.Quiet != 0 {
		t.Errorf("C-101 filed %d report(s) over %d reporting and %d quiet county(s), "+
			"want 2, 1 and 0", out.Reports, out.Reporting, out.Quiet)
	}
	if out.Affected != 51000 || out.LossYuan != 81740000 {
		t.Errorf("C-101 reached %d and lost %d, want 51000 and 81740000",
			out.Affected, out.LossYuan)
	}
	// Nothing is in force over C-101, so there is no worst level at all; the
	// command line is what turns that into a dash.
	if out.LiveWarnings != 0 || out.WorstLevel != "" {
		t.Errorf("C-101 has %d warning(s) in force and a worst level of %q, "+
			"want 0 and no level", out.LiveWarnings, out.WorstLevel)
	}
	if out.Short != 1 {
		t.Errorf("C-101 is short of beds in %d county(s), want 1", out.Short)
	}
}

func TestOverviewOfOneEvent(t *testing.T) {
	svc, ctx := service(t), held(t, "", "E-2601", 30)
	out, err := mustReturn(t, "the overview of E-2601",
		func() (report.Overview, error) { return svc.Overview(ctx) })
	if err != nil {
		t.Fatalf("the overview of E-2601: %v", err)
	}
	if out.Reports != 5 || out.Reporting != 4 || out.Quiet != 10 {
		t.Errorf("E-2601 has %d report(s) over %d reporting and %d quiet county(s), "+
			"want 5, 4 and 10", out.Reports, out.Reporting, out.Quiet)
	}
	if out.Affected != 86500 || out.LossYuan != 134790000 {
		t.Errorf("E-2601 reached %d and lost %d, want 86500 and 134790000",
			out.Affected, out.LossYuan)
	}
	if out.Label != "全域 E-2601 2026-07-18~2026-08-17" {
		t.Errorf("the overview is labelled %q", out.Label)
	}
}

func TestOverviewNeedsTerms(t *testing.T) {
	if _, err := service(t).Overview(context.Background()); err == nil {
		t.Fatalf("an overview with no terms on the context came back")
	} else if errs.CodeOf(err) != errs.CodeNoScope {
		t.Errorf("an overview with no terms reads as %s, want NO_SCOPE", errs.CodeOf(err))
	}
}

func TestEventsBoardIsWorstFirst(t *testing.T) {
	board, err := service(t).Events(held(t, "", "", 30))
	if err != nil {
		t.Fatalf("the event board: %v", err)
	}
	if board.Events != 7 || board.Open != 5 {
		t.Errorf("the board holds %d event(s), %d open, want 7 and 5",
			board.Events, board.Open)
	}
	if board.LossYuan != 479240000 {
		t.Errorf("the board holds %d yuan, want 479240000", board.LossYuan)
	}
	worst := board.Worst()
	if len(worst) != 7 {
		t.Fatalf("the worst board holds %d row(s), want 7", len(worst))
	}
	if worst[0].EventID != "E-2602" {
		t.Errorf("the worst event is %s, want E-2602", worst[0].EventID)
	}
	if worst[0].LossYuan != 163810000 || worst[0].Warnings != 4 {
		t.Errorf("E-2602 cost %d yuan under %d warning(s), want 163810000 and 4",
			worst[0].LossYuan, worst[0].Warnings)
	}
	if worst[0].Days != 5 || !worst[0].Open {
		t.Errorf("E-2602 has run %d day(s) and open is %v, want 5 and true",
			worst[0].Days, worst[0].Open)
	}
	if last := worst[len(worst)-1]; last.EventID != "E-2603" {
		t.Errorf("the mildest event is %s, want E-2603", last.EventID)
	}
	for i := 1; i < len(worst); i++ {
		if worst[i-1].LossYuan < worst[i].LossYuan {
			t.Fatalf("row %d (%d) is milder than row %d (%d): the board is not worst first",
				i-1, worst[i-1].LossYuan, i, worst[i].LossYuan)
		}
	}
}

func TestCountyAndHazardBoards(t *testing.T) {
	svc := service(t)
	counties, err := svc.Counties(held(t, "", "", 30))
	if err != nil {
		t.Fatalf("the county board: %v", err)
	}
	if len(counties.Shares) != 12 {
		t.Errorf("the county board holds %d row(s), want 12", len(counties.Shares))
	}
	if counties.Shares[0].Key != "C-201" {
		t.Errorf("the worst county is %q, want C-201", counties.Shares[0].Key)
	}
	if counties.LossYuan != 479240000 {
		t.Errorf("the county board holds %d yuan, want 479240000", counties.LossYuan)
	}

	hazards, err := svc.Hazards(held(t, "", "", 30))
	if err != nil {
		t.Fatalf("the hazard board: %v", err)
	}
	if hazards.Kinds != 6 {
		t.Errorf("the hazard board covers %d kind(s), want 6", hazards.Kinds)
	}
	if hazards.Shares[0].Name != "台风" {
		t.Errorf("the worst hazard is %q, want 台风", hazards.Shares[0].Name)
	}
	if hazards.LossYuan != 479240000 {
		t.Errorf("the hazard board holds %d yuan, want 479240000", hazards.LossYuan)
	}
}

func TestWarningsRoll(t *testing.T) {
	roll, err := service(t).Warnings(held(t, "", "", 30))
	if err != nil {
		t.Fatalf("the warning roll: %v", err)
	}
	if roll.Warnings != 13 || roll.Live != 5 || roll.Lifted != 1 {
		t.Errorf("the roll holds %d warning(s), %d in force, %d lifted, "+
			"want 13, 5 and 1", roll.Warnings, roll.Live, roll.Lifted)
	}
	if roll.Backed != 10 || roll.Empty != 3 {
		t.Errorf("%d warning(s) were backed by a report and %d were empty, "+
			"want 10 and 3", roll.Backed, roll.Empty)
	}
	if roll.HitPermille != 769 {
		t.Errorf("the hit rate is %d per mille, want 769", roll.HitPermille)
	}
	if roll.Worst != "红色" {
		t.Errorf("the worst level in force is %q, want 红色", roll.Worst)
	}
	severe := roll.Severe()
	if len(severe) != 5 {
		t.Fatalf("the severe board holds %d row(s), want 5", len(severe))
	}
	if severe[0].Level != "red" {
		t.Errorf("the most severe warning in force is %q, want red: the board is "+
			"worst first", severe[0].Level)
	}
	for i := 1; i < len(severe); i++ {
		if severe[i-1].LevelRank < severe[i].LevelRank {
			t.Fatalf("row %d (rank %d) is milder than row %d (rank %d)",
				i-1, severe[i-1].LevelRank, i, severe[i].LevelRank)
		}
	}
	if len(roll.Unbacked()) != 3 {
		t.Errorf("the empty board holds %d row(s), want 3", len(roll.Unbacked()))
	}
	want := map[string][2]int{
		"blue": {4, 0}, "yellow": {3, 1}, "orange": {4, 2}, "red": {2, 2},
	}
	for _, one := range roll.ByLevel {
		pair, ok := want[one.Level]
		if !ok {
			t.Errorf("the roll counts an unknown level %q", one.Level)
			continue
		}
		if one.N != pair[0] || one.Live != pair[1] {
			t.Errorf("%s holds %d warning(s), %d in force, want %d and %d",
				one.Level, one.N, one.Live, pair[0], pair[1])
		}
	}
}

func TestSurveysAndSweepAgree(t *testing.T) {
	svc := service(t)
	surveys, err := svc.Surveys(held(t, "", "", 30))
	if err != nil {
		t.Fatalf("the survey board: %v", err)
	}
	if surveys.Counties != 14 || surveys.Checked != 4 {
		t.Errorf("the survey board covers %d county(s), %d checked, want 14 and 4",
			surveys.Counties, surveys.Checked)
	}
	if surveys.Hit != 3 || surveys.Clear != 1 || surveys.Unvisited != 10 {
		t.Errorf("the survey board holds %d hit, %d clear, %d unvisited, "+
			"want 3, 1 and 10", surveys.Hit, surveys.Clear, surveys.Unvisited)
	}
	if surveys.Households != 4810 {
		t.Errorf("the surveys found %d household(s), want 4810", surveys.Households)
	}
	if surveys.CoverPermille != 285 {
		t.Errorf("the cover is %d per mille, want 285", surveys.CoverPermille)
	}

	sweepCtx := held(t, "", "", 30)
	sweep, err := mustReturn(t, "the sweep",
		func() (fan.Sweep, error) { return svc.Sweep(sweepCtx) })
	if err != nil {
		t.Fatalf("the sweep: %v", err)
	}
	if sweep.Counties != 14 || sweep.Reporting != 12 || sweep.Quiet != 2 {
		t.Errorf("the sweep covered %d county(s), %d reporting, %d quiet, "+
			"want 14, 12 and 2", sweep.Counties, sweep.Reporting, sweep.Quiet)
	}
	if !sweep.Named {
		t.Errorf("a county came back from the sweep without its identifier")
	}
	if sweep.Reports != 19 || sweep.LossYuan != 479240000 {
		t.Errorf("the sweep added up %d report(s) and %d yuan, want 19 and 479240000",
			sweep.Reports, sweep.LossYuan)
	}
	if len(sweep.Silent()) != 2 {
		t.Errorf("the sweep found %d silent county(s), want 2", len(sweep.Silent()))
	}
	if len(sweep.Unchecked()) != 1 {
		t.Errorf("the sweep found %d silent and unchecked county(s), want 1: "+
			"C-304 was checked and C-403 was not", len(sweep.Unchecked()))
	}
}

func TestAudit(t *testing.T) {
	out, err := service(t).Audit(held(t, "", "", 30))
	if err != nil {
		t.Fatalf("the audit: %v", err)
	}
	if out.Reports != 19 || out.Fit != 18 {
		t.Errorf("the audit looked at %d report(s) and %d fitted, want 19 and 18",
			out.Reports, out.Fit)
	}
	if len(out.Refusals) != 1 {
		t.Fatalf("the audit turned up %d refusal(s), want 1: %+v",
			len(out.Refusals), out.Refusals)
	}
	one := out.Refusals[0]
	if one.ReportID != "R-0018" {
		t.Errorf("the refused report is %s, want R-0018", one.ReportID)
	}
	if one.Code != string(errs.CodeStale) {
		t.Errorf("the refusal reads as %s, want STALE: the category comes off the "+
			"bottom of the chain, so the chain has to reach the check's own answer",
			one.Code)
	}
	if !one.Stale {
		t.Errorf("the refusal is not reported as a late filing")
	}
	if one.Depth != 2 {
		t.Errorf("the refusal's chain holds %d failure(s), want 2: the wrapping "+
			"carries the check's answer underneath it", one.Depth)
	}
	if out.Kinds != 1 {
		t.Errorf("the audit covered %d kind(s), want 1", out.Kinds)
	}
	if len(out.ByCode) != 1 || out.ByCode[0].Code != errs.CodeStale || out.ByCode[0].N != 1 {
		t.Errorf("the audit groups the refusals as %+v, want one STALE", out.ByCode)
	}
}

func TestCardAndFold(t *testing.T) {
	svc := service(t)
	card, err := svc.Card(held(t, "", "", 30), "C-101")
	if err != nil {
		t.Fatalf("the card of C-101: %v", err)
	}
	if card.Name != "临江县" || card.Sum.LossYuan != 81740000 {
		t.Errorf("the card of C-101 reads %s / %d yuan", card.Name, card.Sum.LossYuan)
	}

	sum, err := svc.Fold(held(t, "", "", 30), "E-2601")
	if err != nil {
		t.Fatalf("folding E-2601: %v", err)
	}
	if sum.Reports != 5 || sum.Counties != 4 || sum.LossYuan != 134790000 {
		t.Errorf("folding E-2601 gave %d report(s) over %d county(s) and %d yuan, "+
			"want 5, 4 and 134790000", sum.Reports, sum.Counties, sum.LossYuan)
	}

	// E-2606 holds the late filing, so folding it stops and says why.
	if _, err := svc.Fold(held(t, "", "", 30), "E-2606"); err == nil {
		t.Fatalf("folding E-2606 came back, and it holds a report that does not fit")
	} else if errs.CodeOf(err) != errs.CodeConflict {
		t.Errorf("folding E-2606 reads as %s, want CONFLICT", errs.CodeOf(err))
	} else if errs.CodeOf(errs.Deepest(err)) != errs.CodeStale {
		t.Errorf("the bottom of the chain reads as %s, want STALE",
			errs.CodeOf(errs.Deepest(err)))
	}

	if _, err := svc.Fold(held(t, "", "", 30), "E-9999"); errs.CodeOf(err) != errs.CodeNotFound {
		t.Errorf("folding an event that is not on the books reads as %s, want NOT_FOUND",
			errs.CodeOf(err))
	}
}

func TestRoll(t *testing.T) {
	out, err := service(t).Roll(held(t, "", "", 30))
	if err != nil {
		t.Fatalf("the roll: %v", err)
	}
	if out.Counties != 14 || len(out.Lines) != 14 {
		t.Errorf("the roll holds %d county(s) over %d line(s), want 14 and 14",
			out.Counties, len(out.Lines))
	}
	if out.LossYuan != 479240000 {
		t.Errorf("the roll adds up to %d yuan, want 479240000", out.LossYuan)
	}
	// The roll is by identifier, so the first and last lines are settled.
	if out.Lines[0].CountyID != "C-101" {
		t.Errorf("the roll opens at %s, want C-101", out.Lines[0].CountyID)
	}
	if last := out.Lines[len(out.Lines)-1]; last.CountyID != "C-403" {
		t.Errorf("the roll ends at %s, want C-403", last.CountyID)
	}
	states := map[string]string{}
	for _, one := range out.Lines {
		states[one.CountyID] = one.State
	}
	// The roll carries the state's name, and the three names are three different
	// answers: checked with something found, checked with nothing found, and not
	// checked at all.
	if states["C-304"] != "已核查无灾情" {
		t.Errorf("C-304 reads as %q, want 已核查无灾情", states["C-304"])
	}
	if states["C-403"] != "未核查" {
		t.Errorf("C-403 reads as %q, want 未核查", states["C-403"])
	}
	if states["C-103"] != "已核查有灾情" {
		t.Errorf("C-103 reads as %q, want 已核查有灾情", states["C-103"])
	}
}

// TestWorkIsBalanced is the statement the work board rests on: every piece of work
// that was begun was also marked finished.
func TestWorkIsBalanced(t *testing.T) {
	svc := service(t)
	first, second := held(t, "", "", 30), held(t, "", "", 30)
	if _, err := mustReturn(t, "the overview",
		func() (report.Overview, error) { return svc.Overview(first) }); err != nil {
		t.Fatalf("the overview: %v", err)
	}
	if _, err := mustReturn(t, "the sweep",
		func() (fan.Sweep, error) { return svc.Sweep(second) }); err != nil {
		t.Fatalf("the sweep: %v", err)
	}
	out := svc.Work()
	if out.Begun == 0 {
		t.Fatalf("the work board watched nothing")
	}
	if out.Done != out.Begun {
		t.Errorf("%d piece(s) of work were begun and %d marked finished: whoever "+
			"begins a piece of work has to call what Start hands back",
			out.Begun, out.Done)
	}
	if out.Live != 0 {
		t.Errorf("%d piece(s) of work are still in flight, want none", out.Live)
	}
	if !out.Idle || !out.Balanced {
		t.Errorf("the board reads idle=%v balanced=%v, want true and true",
			out.Idle, out.Balanced)
	}
	if len(out.Open) != 0 {
		t.Errorf("the board holds %d unfinished piece(s) of work: %+v",
			len(out.Open), out.Open)
	}
	if out.Peak > out.Limit {
		t.Errorf("the peak in flight was %d against a limit of %d", out.Peak, out.Limit)
	}
	if out.Longest == "" || out.LongestTicks <= 0 {
		t.Errorf("the longest piece of work is %q over %d tick(s)",
			out.Longest, out.LongestTicks)
	}
}
