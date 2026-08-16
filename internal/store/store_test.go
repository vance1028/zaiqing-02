package store_test

import (
	"testing"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/store"
)

func now() time.Time { return model.At(2026, time.August, 16, 18, 0) }

// books builds a small ledger of its own.
func books(t *testing.T) *store.Store {
	t.Helper()
	st := store.New(now())
	for _, one := range []model.County{
		{ID: "C-101", Name: "临江县", Prefecture: "东川", People: 428000, Farmland: 316000},
		{ID: "C-102", Name: "白沙县", Prefecture: "东川", People: 262000, Farmland: 194000},
		{ID: "C-201", Name: "海丰县", Prefecture: "南屏", People: 511000, Farmland: 228000},
	} {
		if err := st.PutCounty(one); err != nil {
			t.Fatalf("put %s: %v", one.ID, err)
		}
	}
	for _, one := range []model.Event{
		{ID: "E-01", Hazard: model.HazardFlood, Name: "洪涝",
			OnsetAt:  model.At(2026, time.August, 9, 6, 0),
			Counties: []string{"C-101", "C-102"}},
		{ID: "E-02", Hazard: model.HazardTyphoon, Name: "台风",
			OnsetAt:  model.At(2026, time.August, 11, 20, 0),
			Counties: []string{"C-201"}},
	} {
		if err := st.PutEvent(one); err != nil {
			t.Fatalf("put %s: %v", one.ID, err)
		}
	}
	for _, one := range []model.Report{
		{ID: "R-01", EventID: "E-01", CountyID: "C-101",
			FiledAt: model.At(2026, time.August, 9, 14, 0), Actor: "a",
			Affected: 1000, Moved: 200, Dead: 1, LossYuan: 100000},
		{ID: "R-02", EventID: "E-01", CountyID: "C-102",
			FiledAt: model.At(2026, time.August, 10, 9, 0), Actor: "b",
			Affected: 2000, Moved: 400, Missing: 1, LossYuan: 200000},
		{ID: "R-03", EventID: "E-02", CountyID: "C-201",
			FiledAt: model.At(2026, time.August, 12, 7, 0), Actor: "c",
			Affected: 3000, Moved: 600, LossYuan: 300000},
	} {
		if err := st.PutReport(one); err != nil {
			t.Fatalf("put %s: %v", one.ID, err)
		}
	}
	return st
}

func TestPutAndReadCounties(t *testing.T) {
	st := books(t)
	one, err := st.County("C-101")
	if err != nil {
		t.Fatalf("read C-101: %v", err)
	}
	if one.Name != "临江县" || one.People != 428000 {
		t.Errorf("C-101 came back as %+v", one)
	}
	if _, err := st.County("C-404"); err == nil {
		t.Errorf("reading a county that is not on the books was allowed")
	} else if got := errs.CodeOf(err); got != errs.CodeNotFound {
		t.Errorf("reading a missing county gave %s, want NOT_FOUND", got)
	}
	rows := st.ListCounties()
	if len(rows) != 3 {
		t.Fatalf("the books hold %d county(s), want 3", len(rows))
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1].ID >= rows[i].ID {
			t.Fatalf("the counties came back out of order: %v", rows)
		}
	}
	ids := st.CountyIDs()
	if len(ids) != 3 || ids[0] != "C-101" {
		t.Errorf("the identifiers came back as %v", ids)
	}
}

func TestPutCountyRefusals(t *testing.T) {
	st := store.New(now())
	if err := st.PutCounty(model.County{Name: "无编号"}); err == nil {
		t.Errorf("a county with no identifier was filed")
	}
	if err := st.PutCounty(model.County{ID: "C-1", People: -1}); err == nil {
		t.Errorf("a county with a negative population was filed")
	}
}

func TestPutEventRefusals(t *testing.T) {
	st := books(t)
	if err := st.PutEvent(model.Event{Hazard: model.HazardFlood, OnsetAt: now()}); err == nil {
		t.Errorf("an event with no identifier was filed")
	}
	if err := st.PutEvent(model.Event{ID: "E-9", Hazard: "meteor", OnsetAt: now()}); err == nil {
		t.Errorf("an event with an unknown hazard was filed")
	}
	if err := st.PutEvent(model.Event{ID: "E-9", Hazard: model.HazardFlood}); err == nil {
		t.Errorf("an event with no onset was filed")
	}
}

func TestListEventsNewestFirst(t *testing.T) {
	st := books(t)
	rows := st.ListEvents()
	if len(rows) != 2 {
		t.Fatalf("the books hold %d event(s), want 2", len(rows))
	}
	if rows[0].ID != "E-02" {
		t.Errorf("the newest event is %s, want E-02", rows[0].ID)
	}
	if _, err := st.Event("E-99"); err == nil {
		t.Errorf("reading an event that is not on the books was allowed")
	}
}

func TestListReportsFilters(t *testing.T) {
	st := books(t)
	all := st.ListReports(store.ReportFilter{})
	if len(all) != 3 {
		t.Fatalf("the books hold %d report(s), want 3", len(all))
	}
	if all[0].ID != "R-03" {
		t.Errorf("the newest report is %s, want R-03", all[0].ID)
	}
	if got := len(st.ListReports(store.ReportFilter{EventID: "E-01"})); got != 2 {
		t.Errorf("event E-01 has %d report(s), want 2", got)
	}
	if got := len(st.ListReports(store.ReportFilter{CountyID: "C-101"})); got != 1 {
		t.Errorf("county C-101 has %d report(s), want 1", got)
	}
	span := st.ListReports(store.ReportFilter{
		From: model.At(2026, time.August, 10, 0, 0),
		To:   model.At(2026, time.August, 12, 0, 0),
	})
	if len(span) != 1 || span[0].ID != "R-02" {
		t.Errorf("the span holds %v", span)
	}
	if _, err := st.Report("R-99"); err == nil {
		t.Errorf("reading a report that is not on the books was allowed")
	}
}

func TestPutReportRefusals(t *testing.T) {
	st := books(t)
	base := model.Report{ID: "R-9", EventID: "E-01", CountyID: "C-101", FiledAt: now()}
	if err := st.PutReport(model.Report{EventID: "E-01", CountyID: "C-101", FiledAt: now()}); err == nil {
		t.Errorf("a report with no identifier was filed")
	}
	missing := base
	missing.EventID = "E-99"
	if err := st.PutReport(missing); err == nil {
		t.Errorf("a report about an event that is not on the books was filed")
	}
	elsewhere := base
	elsewhere.CountyID = "C-404"
	if err := st.PutReport(elsewhere); err == nil {
		t.Errorf("a report from a county that is not on the books was filed")
	}
	undated := base
	undated.FiledAt = time.Time{}
	if err := st.PutReport(undated); err == nil {
		t.Errorf("a report with no filing time was filed")
	}
	negative := base
	negative.Dead = -1
	if err := st.PutReport(negative); err == nil {
		t.Errorf("a report with a negative head count was filed")
	}
}

func TestWarnings(t *testing.T) {
	st := books(t)
	one := model.Warning{
		ID: "W-01", EventID: "E-01", CountyID: "C-101", Level: model.LevelRed,
		IssuedAt: model.At(2026, time.August, 11, 18, 0),
		UntilAt:  model.At(2026, time.August, 17, 18, 0),
	}
	if err := st.PutWarning(one); err != nil {
		t.Fatalf("put W-01: %v", err)
	}
	rows := st.ListWarnings(store.WarningFilter{})
	if len(rows) != 1 || rows[0].ID != "W-01" {
		t.Fatalf("the books hold %v", rows)
	}
	if got := len(st.ListWarnings(store.WarningFilter{CountyID: "C-102"})); got != 0 {
		t.Errorf("county C-102 has %d warning(s), want 0", got)
	}

	bad := one
	bad.ID = "W-02"
	bad.Level = "purple"
	if err := st.PutWarning(bad); err == nil {
		t.Errorf("a warning with an unknown level was filed")
	}
	backwards := one
	backwards.ID = "W-03"
	backwards.UntilAt = backwards.IssuedAt
	if err := st.PutWarning(backwards); err == nil {
		t.Errorf("a warning that stops when it starts was filed")
	}
	elsewhere := one
	elsewhere.ID = "W-04"
	elsewhere.CountyID = "C-404"
	if err := st.PutWarning(elsewhere); err == nil {
		t.Errorf("a warning for a county that is not on the books was filed")
	}
}

func TestSheltersAndTake(t *testing.T) {
	st := books(t)
	if err := st.PutShelter(model.Shelter{
		ID: "S-01", CountyID: "C-101", Name: "一中", Beds: 100, Staying: 40,
		OpenedAt: now(),
	}); err != nil {
		t.Fatalf("put S-01: %v", err)
	}
	if err := st.Take("S-01", 30); err != nil {
		t.Fatalf("moving thirty people into S-01: %v", err)
	}
	one, err := st.Shelter("S-01")
	if err != nil {
		t.Fatalf("read S-01: %v", err)
	}
	if one.Staying != 70 {
		t.Errorf("S-01 holds %d people, want 70", one.Staying)
	}
	if err := st.Take("S-01", 40); err == nil {
		t.Errorf("moving more people in than there are beds was allowed")
	} else if got := errs.CodeOf(err); got != errs.CodeConflict {
		t.Errorf("overfilling gave %s, want CONFLICT", got)
	}
	if err := st.Take("S-01", 0); err == nil {
		t.Errorf("moving nobody in was allowed")
	}
	if err := st.Take("S-99", 1); err == nil {
		t.Errorf("moving people into a shelter that is not on the books was allowed")
	}

	closed := one
	closed.ID = "S-02"
	closed.Closed = true
	closed.Staying = 0
	if err := st.PutShelter(closed); err != nil {
		t.Fatalf("put S-02: %v", err)
	}
	if err := st.Take("S-02", 1); err == nil {
		t.Errorf("moving people into a closed shelter was allowed")
	}
	if got := len(st.ListShelters("C-101")); got != 2 {
		t.Errorf("county C-101 has %d shelter(s), want 2", got)
	}
	if got := len(st.ListShelters("")); got != 2 {
		t.Errorf("the books hold %d shelter(s), want 2", got)
	}
	if err := st.PutShelter(model.Shelter{ID: "S-03", CountyID: "C-101", Beds: 0}); err == nil {
		t.Errorf("a shelter with no beds was filed")
	}
	if err := st.PutShelter(model.Shelter{
		ID: "S-04", CountyID: "C-101", Beds: 10, Staying: 20,
	}); err == nil {
		t.Errorf("a shelter holding more people than beds was filed")
	}
}

func TestSuppliesAndMoves(t *testing.T) {
	st := books(t)
	if err := st.PutSupply(model.Supply{
		ID: "P-01", Name: "折叠床", Unit: "张", Stock: 100, PerHead: 1,
	}); err != nil {
		t.Fatalf("put P-01: %v", err)
	}
	if _, err := st.Supply("P-01"); err != nil {
		t.Fatalf("read P-01: %v", err)
	}
	if _, err := st.Supply("P-99"); err == nil {
		t.Errorf("reading a supply that is not on the books was allowed")
	}
	if err := st.PutSupply(model.Supply{ID: "P-02", Stock: -1}); err == nil {
		t.Errorf("a supply with a negative stock was filed")
	}
	if err := st.PutMove(model.Move{
		ID: "M-01", SupplyID: "P-01", CountyID: "C-101", SentAt: now(), Count: 40,
	}); err != nil {
		t.Fatalf("put M-01: %v", err)
	}
	if got := len(st.ListMoves("C-101")); got != 1 {
		t.Errorf("county C-101 has %d dispatch(es), want 1", got)
	}
	if err := st.PutMove(model.Move{
		ID: "M-02", SupplyID: "P-99", CountyID: "C-101", SentAt: now(), Count: 1,
	}); err == nil {
		t.Errorf("a dispatch of a supply that is not on the books was filed")
	}
	if err := st.PutMove(model.Move{
		ID: "M-03", SupplyID: "P-01", CountyID: "C-101", SentAt: now(), Count: 0,
	}); err == nil {
		t.Errorf("a dispatch of nothing was filed")
	}
}

// TestSurveyBookKeepsTwoAnswersApart states the thing the rest of the ledger reads
// this book by: a place with nothing in it is not the same as no place at all.
func TestSurveyBookKeepsTwoAnswersApart(t *testing.T) {
	st := books(t)
	if err := st.PutSurvey(model.Survey{
		ID: "V-01", CountyID: "C-101", CheckedAt: now(), Actor: "组",
		Households: 120, Note: "两个乡镇",
	}); err != nil {
		t.Fatalf("put V-01: %v", err)
	}
	if err := st.MarkChecked("C-102"); err != nil {
		t.Fatalf("mark C-102 checked: %v", err)
	}

	// C-101 has a place with something in it.
	if !st.Checked("C-101") {
		t.Errorf("C-101 is not reported as checked")
	}
	one, ok := st.Survey("C-101")
	if !ok || one.Households != 120 {
		t.Errorf("C-101's survey came back as %+v (found %v)", one, ok)
	}
	held, ok := st.SurveyOf("C-101")
	if !ok || held == nil || held.ID != "V-01" {
		t.Errorf("C-101's place holds %v (found %v)", held, ok)
	}

	// C-102 has a place with nothing in it.
	if !st.Checked("C-102") {
		t.Errorf("C-102 is not reported as checked, but somebody went")
	}
	if _, ok := st.Survey("C-102"); ok {
		t.Errorf("C-102 handed over a survey it does not have")
	}
	held, ok = st.SurveyOf("C-102")
	if !ok {
		t.Errorf("C-102 has no place in the book, but somebody went")
	}
	if held != nil {
		t.Errorf("C-102's place holds %v, want nothing", held)
	}

	// C-201 has no place at all.
	if st.Checked("C-201") {
		t.Errorf("C-201 is reported as checked, but nobody went")
	}
	if _, ok := st.SurveyOf("C-201"); ok {
		t.Errorf("C-201 has a place in the book, but nobody went")
	}

	ids := st.CheckedIDs()
	if len(ids) != 2 || ids[0] != "C-101" || ids[1] != "C-102" {
		t.Errorf("the checked counties are %v, want C-101 and C-102", ids)
	}
	if err := st.MarkChecked("C-404"); err == nil {
		t.Errorf("marking a county that is not on the books was allowed")
	}
	if err := st.PutSurvey(model.Survey{CountyID: "C-101", CheckedAt: now()}); err == nil {
		t.Errorf("a survey with no identifier was filed")
	}
	if err := st.PutSurvey(model.Survey{ID: "V-9", CountyID: "C-101"}); err == nil {
		t.Errorf("a survey with no time was filed")
	}
	if err := st.PutSurvey(model.Survey{
		ID: "V-9", CountyID: "C-101", CheckedAt: now(), Households: -1,
	}); err == nil {
		t.Errorf("a survey with a negative household count was filed")
	}
}

func TestSurveyIsACopy(t *testing.T) {
	st := books(t)
	one := model.Survey{
		ID: "V-01", CountyID: "C-101", CheckedAt: now(), Actor: "组", Households: 120,
	}
	if err := st.PutSurvey(one); err != nil {
		t.Fatalf("put V-01: %v", err)
	}
	one.Households = 999
	back, ok := st.Survey("C-101")
	if !ok {
		t.Fatalf("C-101's survey is gone")
	}
	if back.Households != 120 {
		t.Errorf("the books changed with the caller's copy: %d household(s)", back.Households)
	}
}

func TestCounts(t *testing.T) {
	st := books(t)
	if err := st.PutSurvey(model.Survey{
		ID: "V-01", CountyID: "C-101", CheckedAt: now(), Households: 10,
	}); err != nil {
		t.Fatalf("put V-01: %v", err)
	}
	if err := st.MarkChecked("C-102"); err != nil {
		t.Fatalf("mark C-102 checked: %v", err)
	}
	counts := st.Counts()
	if counts.Counties != 3 || counts.Events != 2 || counts.Reports != 3 {
		t.Errorf("the counts read %+v", counts)
	}
	if counts.Checked != 2 {
		t.Errorf("%d county(s) checked, want 2", counts.Checked)
	}
	if counts.Surveys != 1 {
		t.Errorf("%d survey(s) to read, want 1", counts.Surveys)
	}
	if !st.Now().Equal(now()) {
		t.Errorf("the books are pinned to %s", model.Clock(st.Now()))
	}
}
