package intake_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/intake"
	"zaiqing/internal/model"
	"zaiqing/internal/store"
)

// books builds a small ledger of its own, so these statements do not depend on the
// demonstration data.
func books(t *testing.T) *store.Store {
	t.Helper()
	st := store.New(model.At(2026, time.August, 16, 18, 0))
	for _, one := range []model.County{
		{ID: "C-101", Name: "临江县", Prefecture: "东川", People: 428000, Farmland: 316000},
		{ID: "C-102", Name: "白沙县", Prefecture: "东川", People: 262000, Farmland: 194000},
		{ID: "C-900", Name: "小县", Prefecture: "东川", People: 1000, Farmland: 500},
	} {
		if err := st.PutCounty(one); err != nil {
			t.Fatalf("put %s: %v", one.ID, err)
		}
	}
	if err := st.PutEvent(model.Event{
		ID: "E-01", Hazard: model.HazardFlood, Name: "八月洪涝",
		OnsetAt:  model.At(2026, time.August, 9, 6, 0),
		Counties: []string{"C-101", "C-102", "C-900"},
	}); err != nil {
		t.Fatalf("put an event: %v", err)
	}
	return st
}

// event reads the demonstration event back.
func event(t *testing.T, st *store.Store) model.Event {
	t.Helper()
	one, err := st.Event("E-01")
	if err != nil {
		t.Fatalf("read the event: %v", err)
	}
	return one
}

// fine is a report that fits.
func fine() model.Report {
	return model.Report{
		ID: "R-0001", EventID: "E-01", CountyID: "C-101",
		FiledAt: model.At(2026, time.August, 10, 9, 0), Actor: "临江应急",
		Affected: 1000, Moved: 200, Dead: 1, HousesDown: 10,
		CropArea: 500, LossYuan: 100000,
	}
}

// TestVerdictCarriesTheCheckUnderneath is the plain statement of what a refusal
// promises: the reason is underneath it, and it can be asked for.
func TestVerdictCarriesTheCheckUnderneath(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	one := fine()
	one.FiledAt = model.At(2026, time.August, 4, 9, 0) // before the event began

	got := svc.Verdict(event(t, st), one)
	if got == nil {
		t.Fatalf("a report filed before the event began was not refused")
	}
	if !errors.Is(got, errs.ErrConflict) {
		t.Errorf("the refusal is not recognised as a CONFLICT: %v: "+
			"the value handed to the wrapping verb has to be the check's own answer",
			got)
	}
	if got := errs.CodeOf(errs.Deepest(got)); got != errs.CodeConflict {
		t.Errorf("the bottom of the chain is %s, want CONFLICT", got)
	}
	if n := errs.Depth(got); n != 2 {
		t.Errorf("the refusal's chain holds %d failure(s), want 2", n)
	}
	if under := errors.Unwrap(got); under == nil {
		t.Errorf("the refusal carries nothing underneath it")
	}
}

// TestVerdictNeverPrintsABadVerb is the sharpest statement of the bug this guards
// against: handing a nil failure to the wrapping verb leaves a formatting complaint
// in the message where the reason should be.
func TestVerdictNeverPrintsABadVerb(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	held := event(t, st)

	cases := []struct {
		what string
		fix  func(*model.Report)
	}{
		{"filed before the event began", func(r *model.Report) {
			r.FiledAt = model.At(2026, time.August, 4, 9, 0)
		}},
		{"filed far too late", func(r *model.Report) {
			r.FiledAt = model.At(2026, time.August, 30, 9, 0)
		}},
		{"about another event", func(r *model.Report) { r.EventID = "E-99" }},
		{"more people reached than live there", func(r *model.Report) {
			r.CountyID = "C-900"
			r.Affected = 9000
			r.Moved = 10
		}},
		{"more people moved than reached", func(r *model.Report) {
			r.Affected = 100
			r.Moved = 900
		}},
		{"more cropland than the county has", func(r *model.Report) {
			r.CountyID = "C-900"
			r.Affected = 100
			r.Moved = 10
			r.CropArea = 900000
		}},
	}

	for _, one := range cases {
		row := fine()
		one.fix(&row)
		got := svc.Verdict(held, row)
		if got == nil {
			t.Errorf("a report %s was not refused", one.what)
			continue
		}
		text := got.Error()
		if strings.Contains(text, "%!w") || strings.Contains(text, "<nil>") {
			t.Errorf("the refusal of a report %s reads %q: "+
				"a nil failure was handed to the wrapping verb, so the reason is gone "+
				"and a formatting complaint took its place", one.what, text)
		}
		if errors.Unwrap(got) == nil {
			t.Errorf("the refusal of a report %s carries nothing underneath it: %q",
				one.what, text)
		}
	}
}

// TestVerdictOfEveryCode walks the categories one by one and asks the refusal what
// it is.
func TestVerdictOfEveryCode(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	held := event(t, st)

	cases := []struct {
		what string
		code errs.Code
		fix  func(*model.Report)
	}{
		{"about another event", errs.CodeBadRequest, func(r *model.Report) { r.EventID = "E-99" }},
		{"from a county the event never reached", errs.CodeNotFound, func(r *model.Report) {
			r.CountyID = "C-102"
			// The event does reach C-102, so take it out of reach another way.
			r.EventID = "E-01"
			r.CountyID = "C-404"
		}},
		{"filed before the onset", errs.CodeConflict, func(r *model.Report) {
			r.FiledAt = model.At(2026, time.August, 4, 9, 0)
		}},
		{"filed too late", errs.CodeStale, func(r *model.Report) {
			r.FiledAt = model.At(2026, time.August, 30, 9, 0)
		}},
	}

	for _, one := range cases {
		row := fine()
		one.fix(&row)
		got := svc.Verdict(held, row)
		if got == nil {
			t.Errorf("a report %s was not refused", one.what)
			continue
		}
		if code := errs.CodeOf(errs.Deepest(got)); code != one.code {
			t.Errorf("the bottom of the chain for a report %s is %s, want %s (%v)",
				one.what, code, one.code, got)
		}
		if !errors.Is(got, sentinel(one.code)) {
			t.Errorf("the refusal of a report %s is not recognised as %s: %v",
				one.what, one.code, got)
		}
	}
}

// sentinel pairs a code with the sentinel that stands for it.
func sentinel(code errs.Code) error {
	switch code {
	case errs.CodeBadRequest:
		return errs.ErrBadRequest
	case errs.CodeNotFound:
		return errs.ErrNotFound
	case errs.CodeStale:
		return errs.ErrStale
	case errs.CodeConflict:
		return errs.ErrConflict
	case errs.CodeNoRows:
		return errs.ErrNoRows
	case errs.CodeNoScope:
		return errs.ErrNoScope
	default:
		return errs.ErrInternal
	}
}

// TestVerdictOfAReportThatFits states that a report which fits is not refused.
func TestVerdictOfAReportThatFits(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	if got := svc.Verdict(event(t, st), fine()); got != nil {
		t.Fatalf("a report that fits was refused: %v", got)
	}
}

// TestVerdictOfAMissingCounty states the other failure that can be in play: when
// reading the county fails, that is the reason, and it is carried too.
func TestVerdictOfAMissingCounty(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	one := fine()
	one.CountyID = "C-404"

	got := svc.Verdict(event(t, st), one)
	if got == nil {
		t.Fatalf("a report from a county that is not on the books was not refused")
	}
	if !errors.Is(got, errs.ErrNotFound) {
		t.Errorf("the refusal is not recognised as a NOT_FOUND: %v", got)
	}
	if strings.Contains(got.Error(), "%!w") {
		t.Errorf("the refusal reads %q", got.Error())
	}
	if errors.Unwrap(got) == nil {
		t.Errorf("the refusal carries nothing underneath it: %q", got.Error())
	}
}

// TestVerdictNamesTheCounty states that the message says which county the report
// came from, which is only possible because the county was read first.
func TestVerdictNamesTheCounty(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	one := fine()
	one.FiledAt = model.At(2026, time.August, 30, 9, 0)

	got := svc.Verdict(event(t, st), one)
	if got == nil {
		t.Fatalf("a report filed far too late was not refused")
	}
	if !strings.Contains(got.Error(), "临江县") {
		t.Errorf("the refusal does not name the county: %q", got.Error())
	}
	if !strings.Contains(got.Error(), "the limit is 10") {
		t.Errorf("the refusal does not carry the check's own words: %q", got.Error())
	}
}

// TestVerdictOverALongRun does the same thing many times over, so a chain that
// loses its bottom cannot hide behind one lucky case.
func TestVerdictOverALongRun(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	held := event(t, st)

	for i := 0; i < 20; i++ {
		row := fine()
		row.ID = "R-" + string(rune('a'+i))
		row.FiledAt = model.At(2026, time.August, 25+i%5, 9, 0)
		got := svc.Verdict(held, row)
		if got == nil {
			t.Fatalf("report %s filed on %s was not refused",
				row.ID, model.Stamp(row.FiledAt))
		}
		if code := errs.CodeOf(errs.Deepest(got)); code != errs.CodeStale {
			t.Errorf("report %s: the bottom of the chain is %s, want STALE (%v)",
				row.ID, code, got)
		}
		if n := errs.Depth(got); n != 2 {
			t.Errorf("report %s: the chain holds %d failure(s), want 2", row.ID, n)
		}
	}
}

// TestVerdictThroughFold states that folding an event stops with a chain a caller
// can read the category off.
func TestVerdictThroughFold(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	if err := st.PutReport(fine()); err != nil {
		t.Fatalf("put a report that fits: %v", err)
	}
	late := fine()
	late.ID = "R-0002"
	late.FiledAt = model.At(2026, time.August, 30, 9, 0)
	if err := st.PutReport(late); err != nil {
		t.Fatalf("put a late report: %v", err)
	}

	_, err := svc.Fold("E-01")
	if err == nil {
		t.Fatalf("folding an event with a late report did not stop")
	}
	if strings.Contains(err.Error(), "%!w") {
		t.Errorf("folding failed with %q", err.Error())
	}
	if !errors.Is(err, errs.ErrStale) {
		t.Errorf("the failure from folding is not recognised as a STALE: %v", err)
	}
	if code := errs.CodeOf(errs.Deepest(err)); code != errs.CodeStale {
		t.Errorf("the bottom of the folding chain is %s, want STALE", code)
	}
	if n := errs.Depth(err); n != 3 {
		t.Errorf("the folding chain holds %d failure(s), want 3", n)
	}
}

// TestVerdictThroughLook states that the audit board groups the refusals by the
// category at the bottom of each chain.
func TestVerdictThroughLook(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	if err := st.PutReport(fine()); err != nil {
		t.Fatalf("put a report that fits: %v", err)
	}
	late := fine()
	late.ID = "R-0002"
	late.FiledAt = model.At(2026, time.August, 30, 9, 0)
	if err := st.PutReport(late); err != nil {
		t.Fatalf("put a late report: %v", err)
	}
	early := fine()
	early.ID = "R-0003"
	early.FiledAt = model.At(2026, time.August, 1, 9, 0)
	if err := st.PutReport(early); err != nil {
		t.Fatalf("put an early report: %v", err)
	}

	audit := svc.Look()
	if audit.Reports != 3 {
		t.Fatalf("the audit looked at %d report(s), want 3", audit.Reports)
	}
	if audit.Fit != 1 {
		t.Errorf("%d report(s) fitted, want 1", audit.Fit)
	}
	if len(audit.Refusals) != 2 {
		t.Fatalf("%d refusal(s), want 2", len(audit.Refusals))
	}
	if audit.Kinds != 2 {
		t.Errorf("the refusals cover %d kind(s), want 2: %v", audit.Kinds, audit.ByCode)
	}
	want := map[string]string{"R-0002": "STALE", "R-0003": "CONFLICT"}
	for _, one := range audit.Refusals {
		if one.Code != want[one.ReportID] {
			t.Errorf("%s is filed under %s, want %s (%s)",
				one.ReportID, one.Code, want[one.ReportID], one.Why)
		}
		if one.Depth != 2 {
			t.Errorf("%s's chain holds %d failure(s), want 2", one.ReportID, one.Depth)
		}
		if strings.Contains(one.Why, "%!w") {
			t.Errorf("%s's reason reads %q", one.ReportID, one.Why)
		}
	}
	if !audit.Refusals[0].Stale && !audit.Refusals[1].Stale {
		t.Errorf("neither refusal is reported as a late report: %v", audit.Refusals)
	}
}

// TestVerdictThroughTake states that filing a report that does not fit is refused
// with a chain, and that the report is not filed.
func TestVerdictThroughTake(t *testing.T) {
	st := books(t)
	svc := intake.New(st)
	late := fine()
	late.FiledAt = model.At(2026, time.August, 30, 9, 0)

	err := svc.Take(late)
	if err == nil {
		t.Fatalf("taking a late report was allowed")
	}
	if strings.Contains(err.Error(), "%!w") {
		t.Errorf("taking a late report failed with %q", err.Error())
	}
	if !errors.Is(err, errs.ErrStale) {
		t.Errorf("the refusal from taking is not recognised as a STALE: %v", err)
	}
	if _, read := st.Report(late.ID); read == nil {
		t.Errorf("the late report was filed anyway")
	}
	if err := svc.Take(fine()); err != nil {
		t.Errorf("taking a report that fits: %v", err)
	}
}
