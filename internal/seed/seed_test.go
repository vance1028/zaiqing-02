package seed_test

import (
	"testing"
	"time"

	"zaiqing/internal/model"
	"zaiqing/internal/seed"
)

func TestNowIsPinned(t *testing.T) {
	want := model.At(2026, time.August, 16, 18, 0)
	if !seed.Now().Equal(want) {
		t.Errorf("the demonstration ledger is pinned to %s, want %s",
			model.Clock(seed.Now()), model.Clock(want))
	}
}

func TestTheBooksHoldWhatTheyShould(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	counts := st.Counts()
	cases := []struct {
		what string
		got  int
		want int
	}{
		{"counties", counts.Counties, 14},
		{"events", counts.Events, 7},
		{"reports", counts.Reports, 19},
		{"warnings", counts.Warnings, 13},
		{"shelters", counts.Shelters, 12},
		{"supplies", counts.Supplies, 6},
		{"moves", counts.Moves, 12},
		{"checked counties", counts.Checked, 4},
		{"surveys to read", counts.Surveys, 3},
	}
	for _, one := range cases {
		if one.got != one.want {
			t.Errorf("the books hold %d %s, want %d", one.got, one.what, one.want)
		}
	}
}

// TestCheckedAndClearAreTwoAnswers is the statement the whole survey book rests
// on: a county that was checked and had nothing to report is not the same as a
// county nobody has been to.
func TestCheckedAndClearAreTwoAnswers(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}

	// C-304 was checked and had nothing to report: it has a place in the book and
	// nothing in it.
	if !st.Checked("C-304") {
		t.Errorf("C-304 was checked and does not read as checked")
	}
	if one, ok := st.Survey("C-304"); ok {
		t.Errorf("C-304 has a survey to read: %+v", one)
	}
	place, ok := st.SurveyOf("C-304")
	if !ok {
		t.Errorf("C-304 has no place in the survey book")
	}
	if place != nil {
		t.Errorf("C-304's place in the survey book holds something: %+v", place)
	}

	// C-403 nobody has been to: no place at all.
	if st.Checked("C-403") {
		t.Errorf("C-403 has not been visited and reads as checked")
	}
	if _, ok := st.SurveyOf("C-403"); ok {
		t.Errorf("C-403 has a place in the survey book")
	}

	// C-103 was checked and had something to report.
	if !st.Checked("C-103") {
		t.Errorf("C-103 was checked and does not read as checked")
	}
	one, ok := st.Survey("C-103")
	if !ok {
		t.Fatalf("C-103 has no survey to read")
	}
	if one.ID != "V-0001" || one.Households != 1240 {
		t.Errorf("C-103's survey is %s over %d household(s), want V-0001 and 1240",
			one.ID, one.Households)
	}
}

func TestCheckedIDs(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	want := []string{"C-103", "C-104", "C-304", "C-402"}
	got := st.CheckedIDs()
	if len(got) != len(want) {
		t.Fatalf("the checked counties are %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("the checked counties are %v, want %v", got, want)
		}
	}
}

func TestEveryReportPointsAtSomethingReal(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	for _, event := range st.ListEvents() {
		if _, err := st.Event(event.ID); err != nil {
			t.Errorf("event %s cannot be read back: %v", event.ID, err)
		}
		for _, id := range event.Counties {
			if _, err := st.County(id); err != nil {
				t.Errorf("event %s reaches county %s, which is not on the books",
					event.ID, id)
			}
		}
	}
}

// TestTheLateReportIsThere keeps the one deliberately non-conforming report in the
// demonstration data, because the audit board is built on it.
func TestTheLateReportIsThere(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	one, err := st.Report("R-0018")
	if err != nil {
		t.Fatalf("read R-0018: %v", err)
	}
	event, err := st.Event(one.EventID)
	if err != nil {
		t.Fatalf("read the event R-0018 is about: %v", err)
	}
	days := model.Days(event.OnsetAt, one.FiledAt)
	if days != 25 {
		t.Errorf("R-0018 came in %d day(s) after %s began, want 25", days, event.ID)
	}
}

func TestTheClosedShelterIsThere(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	one, err := st.Shelter("S-0012")
	if err != nil {
		t.Fatalf("read S-0012: %v", err)
	}
	if !one.Closed {
		t.Errorf("S-0012 is meant to be shut and is open")
	}
	if one.Free() != 0 {
		t.Errorf("a shut shelter has %d bed(s) left, want 0", one.Free())
	}
}

func TestTheClosedEventsAreThere(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	open, closed := 0, 0
	for _, one := range st.ListEvents() {
		if one.Open() {
			open++
			continue
		}
		closed++
	}
	if open != 5 || closed != 2 {
		t.Errorf("%d event(s) are open and %d closed, want 5 and 2", open, closed)
	}
}
