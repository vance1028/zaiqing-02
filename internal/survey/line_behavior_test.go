package survey_test

import (
	"testing"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/scope"
	"zaiqing/internal/store"
	"zaiqing/internal/survey"
)

// books builds a small ledger of its own: three counties checked with something to
// report, two checked with nothing to report, and three nobody has been to.
func books(t *testing.T) *store.Store {
	t.Helper()
	st := store.New(model.At(2026, time.August, 16, 18, 0))
	for _, one := range []model.County{
		{ID: "C-101", Name: "临江县", Prefecture: "东川", People: 428000, Farmland: 316000},
		{ID: "C-102", Name: "白沙县", Prefecture: "东川", People: 262000, Farmland: 194000},
		{ID: "C-103", Name: "云岭县", Prefecture: "东川", People: 173000, Farmland: 88000},
		{ID: "C-201", Name: "海丰县", Prefecture: "南屏", People: 511000, Farmland: 228000},
		{ID: "C-202", Name: "潮安县", Prefecture: "南屏", People: 344000, Farmland: 156000},
		{ID: "C-301", Name: "陇右县", Prefecture: "北原", People: 145000, Farmland: 402000},
		{ID: "C-302", Name: "长塬县", Prefecture: "北原", People: 118000, Farmland: 356000},
		{ID: "C-401", Name: "松溪县", Prefecture: "西岭", People: 89000, Farmland: 51000},
	} {
		if err := st.PutCounty(one); err != nil {
			t.Fatalf("put %s: %v", one.ID, err)
		}
	}
	for _, one := range []model.Survey{
		{ID: "V-0001", CountyID: "C-101", CheckedAt: model.At(2026, time.August, 13, 10, 0),
			Actor: "省核查组", Households: 1240, Note: "逐村核查"},
		{ID: "V-0002", CountyID: "C-103", CheckedAt: model.At(2026, time.August, 14, 9, 0),
			Actor: "市核查组", Households: 410, Note: "沿河两个乡镇"},
		{ID: "V-0003", CountyID: "C-201", CheckedAt: model.At(2026, time.August, 15, 8, 0),
			Actor: "省核查组", Households: 3160, Note: "老城砖木结构"},
	} {
		if err := st.PutSurvey(one); err != nil {
			t.Fatalf("put %s: %v", one.ID, err)
		}
	}
	// Checked, and there was nothing to report. These are the two the ledger keeps
	// apart from the counties nobody has been to.
	for _, id := range []string{"C-202", "C-301"} {
		if err := st.MarkChecked(id); err != nil {
			t.Fatalf("mark %s checked: %v", id, err)
		}
	}
	return st
}

// TestLineOfACountyCheckedWithNothingToReport is the plain statement of what the
// survey book promises about such a county: it is checked, there is nothing to
// read, and asking does not take the ledger down.
func TestLineOfACountyCheckedWithNothingToReport(t *testing.T) {
	svc := survey.New(books(t))

	one, err := svc.Line("C-202")
	if err != nil {
		t.Fatalf("reading what the book says about C-202: %v", err)
	}
	if !one.Checked {
		t.Errorf("C-202 is reported as not checked, but somebody went")
	}
	if one.State != string(survey.StateClear) {
		t.Errorf("C-202 is in state %q, want %q: a county with a place in the book "+
			"and nothing in it was checked and had nothing to report",
			one.State, survey.StateClear)
	}
	if one.StateName != "已核查无灾情" {
		t.Errorf("C-202 reads %q, want 已核查无灾情", one.StateName)
	}
	if one.SurveyID != "" {
		t.Errorf("C-202 carries survey %q, but there is nothing to read", one.SurveyID)
	}
	if one.Households != 0 {
		t.Errorf("C-202 reports %d household(s), want none", one.Households)
	}
	if one.Actor != "" || one.CheckedAt != "" || one.Note != "" {
		t.Errorf("C-202 carries fields off a survey that does not exist: %+v", one)
	}
	if one.Name != "临江县" && one.Name != "潮安县" {
		t.Errorf("C-202 is named %q", one.Name)
	}
}

// TestLineOfEveryCountyCheckedWithNothingToReport does the same for every such
// county, so one lucky case cannot carry the statement.
func TestLineOfEveryCountyCheckedWithNothingToReport(t *testing.T) {
	svc := survey.New(books(t))
	for _, id := range []string{"C-202", "C-301"} {
		one, err := svc.Line(id)
		if err != nil {
			t.Errorf("reading what the book says about %s: %v", id, err)
			continue
		}
		if !one.Checked {
			t.Errorf("%s is reported as not checked", id)
		}
		if one.State != string(survey.StateClear) {
			t.Errorf("%s is in state %q, want %q", id, one.State, survey.StateClear)
		}
	}
}

// TestLineOfACountyNobodyHasBeenTo states the third state, and that it is not the
// same as the second.
func TestLineOfACountyNobodyHasBeenTo(t *testing.T) {
	svc := survey.New(books(t))
	one, err := svc.Line("C-302")
	if err != nil {
		t.Fatalf("reading what the book says about C-302: %v", err)
	}
	if one.Checked {
		t.Errorf("C-302 is reported as checked, but nobody has been")
	}
	if one.State != string(survey.StateUnvisited) {
		t.Errorf("C-302 is in state %q, want %q", one.State, survey.StateUnvisited)
	}
	if one.StateName != "未核查" {
		t.Errorf("C-302 reads %q, want 未核查", one.StateName)
	}

	clear, err := svc.Line("C-202")
	if err != nil {
		t.Fatalf("reading what the book says about C-202: %v", err)
	}
	if clear.State == one.State {
		t.Errorf("a county that was checked and a county nobody has been to are in "+
			"the same state %q: they are two different answers", one.State)
	}
}

// TestLineOfACountyWithASurvey states the first state, which is the one that reads
// fields off a survey.
func TestLineOfACountyWithASurvey(t *testing.T) {
	svc := survey.New(books(t))
	one, err := svc.Line("C-101")
	if err != nil {
		t.Fatalf("reading what the book says about C-101: %v", err)
	}
	if !one.Checked {
		t.Errorf("C-101 is reported as not checked")
	}
	if one.State != string(survey.StateHit) {
		t.Errorf("C-101 is in state %q, want %q", one.State, survey.StateHit)
	}
	if one.SurveyID != "V-0001" {
		t.Errorf("C-101 carries survey %q, want V-0001", one.SurveyID)
	}
	if one.Households != 1240 {
		t.Errorf("C-101 reports %d household(s), want 1240", one.Households)
	}
	if one.Actor != "省核查组" {
		t.Errorf("C-101 was checked by %q, want 省核查组", one.Actor)
	}
	if one.CheckedAt != "2026-08-13 10:00" {
		t.Errorf("C-101 was checked at %q, want 2026-08-13 10:00", one.CheckedAt)
	}
	if one.Note != "逐村核查" {
		t.Errorf("C-101's note reads %q", one.Note)
	}
}

// TestLineOfACountyNotOnTheBooks states the refusal.
func TestLineOfACountyNotOnTheBooks(t *testing.T) {
	svc := survey.New(books(t))
	_, err := svc.Line("C-404")
	if err == nil {
		t.Fatalf("reading a county that is not on the books was allowed")
	}
	if got := errs.CodeOf(err); got != errs.CodeNotFound {
		t.Errorf("reading a county that is not on the books gave %s, want NOT_FOUND", got)
	}
}

// TestLineOverEveryCounty walks all eight, which is how the board is built, so a
// county with a place and nothing in it cannot be skipped over.
func TestLineOverEveryCounty(t *testing.T) {
	st := books(t)
	svc := survey.New(st)
	want := map[string]survey.State{
		"C-101": survey.StateHit,
		"C-102": survey.StateUnvisited,
		"C-103": survey.StateHit,
		"C-201": survey.StateHit,
		"C-202": survey.StateClear,
		"C-301": survey.StateClear,
		"C-302": survey.StateUnvisited,
		"C-401": survey.StateUnvisited,
	}
	for _, county := range st.ListCounties() {
		one, err := svc.Line(county.ID)
		if err != nil {
			t.Errorf("reading what the book says about %s: %v", county.ID, err)
			continue
		}
		if one.State != string(want[county.ID]) {
			t.Errorf("%s is in state %q, want %q", county.ID, one.State, want[county.ID])
		}
	}
}

// TestLineThroughTheBoard states the numbers the board adds up to, which it can
// only do if every county's line came back.
func TestLineThroughTheBoard(t *testing.T) {
	svc := survey.New(books(t))
	board, err := svc.Read(scope.Terms{
		Actor: "test",
		Span:  scope.Back(model.At(2026, time.August, 16, 18, 0), 30),
	})
	if err != nil {
		t.Fatalf("building the survey board: %v", err)
	}
	if board.Counties != 8 {
		t.Fatalf("the board covers %d county(s), want 8", board.Counties)
	}
	if board.Checked != 5 {
		t.Errorf("%d county(s) have been checked, want 5", board.Checked)
	}
	if board.Hit != 3 {
		t.Errorf("%d county(s) were checked and had something to report, want 3", board.Hit)
	}
	if board.Clear != 2 {
		t.Errorf("%d county(s) were checked and had nothing to report, want 2", board.Clear)
	}
	if board.Unvisited != 3 {
		t.Errorf("%d county(s) nobody has been to, want 3", board.Unvisited)
	}
	if board.Households != 4810 {
		t.Errorf("the surveys found %d household(s) between them, want 4810", board.Households)
	}
	if board.CoverPermille != 625 {
		t.Errorf("the cover is %d per mille, want 625", board.CoverPermille)
	}
	if len(board.ByState) != 3 {
		t.Fatalf("the board breaks down into %d state(s), want 3", len(board.ByState))
	}
	if board.ByState[0].N != 3 || board.ByState[1].N != 2 || board.ByState[2].N != 3 {
		t.Errorf("the breakdown reads %v", board.ByState)
	}
}

// TestLineThroughTheBoardsLists states the three lists the board hands out.
func TestLineThroughTheBoardsLists(t *testing.T) {
	svc := survey.New(books(t))
	board, err := svc.Read(scope.Terms{
		Actor: "test",
		Span:  scope.Back(model.At(2026, time.August, 16, 18, 0), 30),
	})
	if err != nil {
		t.Fatalf("building the survey board: %v", err)
	}
	biggest := board.Biggest()
	if len(biggest) != 3 {
		t.Fatalf("%d county(s) have a survey to read, want 3", len(biggest))
	}
	if biggest[0].CountyID != "C-201" {
		t.Errorf("the biggest survey is %s, want C-201", biggest[0].CountyID)
	}
	if biggest[2].CountyID != "C-103" {
		t.Errorf("the smallest survey is %s, want C-103", biggest[2].CountyID)
	}
	clear := board.ClearLines()
	if len(clear) != 2 {
		t.Errorf("%d county(s) were checked and had nothing to report, want 2", len(clear))
	}
	missing := board.Missing()
	if len(missing) != 3 {
		t.Errorf("%d county(s) nobody has been to, want 3", len(missing))
	}
	for _, one := range clear {
		for _, other := range missing {
			if one.CountyID == other.CountyID {
				t.Errorf("%s is in both lists", one.CountyID)
			}
		}
	}
}

// TestLineHouseholdsRefusesWhenThereIsNothingToRead states that a county with
// nothing to read is refused rather than answered with a zero that would look like
// a real finding.
func TestLineHouseholdsRefusesWhenThereIsNothingToRead(t *testing.T) {
	svc := survey.New(books(t))
	if got, err := svc.Households("C-101"); err != nil || got != 1240 {
		t.Errorf("C-101 reports %d household(s) (%v), want 1240", got, err)
	}
	for _, id := range []string{"C-202", "C-301", "C-302"} {
		_, err := svc.Households(id)
		if err == nil {
			t.Errorf("%s answered with a household count it does not have", id)
			continue
		}
		if got := errs.CodeOf(err); got != errs.CodeNoRows {
			t.Errorf("%s gave %s, want NO_ROWS", id, got)
		}
	}
}

// TestLineAfterMarkingACountyChecked states that marking a county checked moves it
// from the third state to the second and no further.
func TestLineAfterMarkingACountyChecked(t *testing.T) {
	st := books(t)
	svc := survey.New(st)
	before, err := svc.Line("C-401")
	if err != nil {
		t.Fatalf("reading C-401: %v", err)
	}
	if before.State != string(survey.StateUnvisited) {
		t.Fatalf("C-401 starts in state %q", before.State)
	}
	if err := st.MarkChecked("C-401"); err != nil {
		t.Fatalf("mark C-401 checked: %v", err)
	}
	after, err := svc.Line("C-401")
	if err != nil {
		t.Fatalf("reading C-401 again: %v", err)
	}
	if after.State != string(survey.StateClear) {
		t.Errorf("C-401 is in state %q after being marked checked, want %q",
			after.State, survey.StateClear)
	}
	if after.SurveyID != "" || after.Households != 0 {
		t.Errorf("C-401 carries a survey after being marked checked: %+v", after)
	}
}

// TestLineOfManyCountiesCheckedWithNothingToReport marks a long run of counties
// checked, so a reader that goes straight from "there is a place" to "read it"
// cannot get through by luck.
func TestLineOfManyCountiesCheckedWithNothingToReport(t *testing.T) {
	st := books(t)
	svc := survey.New(st)
	for _, county := range st.ListCounties() {
		if _, ok := st.SurveyOf(county.ID); ok {
			continue
		}
		if err := st.MarkChecked(county.ID); err != nil {
			t.Fatalf("mark %s checked: %v", county.ID, err)
		}
	}
	board, err := svc.Read(scope.Terms{
		Actor: "test",
		Span:  scope.Back(model.At(2026, time.August, 16, 18, 0), 30),
	})
	if err != nil {
		t.Fatalf("building the survey board with every county checked: %v", err)
	}
	if board.Unvisited != 0 {
		t.Errorf("%d county(s) still unvisited", board.Unvisited)
	}
	if board.Clear != 5 {
		t.Errorf("%d county(s) checked with nothing to report, want 5", board.Clear)
	}
	if board.CoverPermille != 1000 {
		t.Errorf("the cover is %d per mille, want 1000", board.CoverPermille)
	}
}
