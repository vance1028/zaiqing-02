package shelter_test

import (
	"testing"

	"zaiqing/internal/scope"
	"zaiqing/internal/seed"
	"zaiqing/internal/shelter"
	"zaiqing/internal/store"
)

func books(t *testing.T) *store.Store {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	return st
}

func whole() scope.Terms {
	return scope.Terms{Span: scope.Back(seed.Now(), 30), Actor: "test", Raw: true}
}

func TestBoardOverTheWholeArea(t *testing.T) {
	board := shelter.New(books(t)).Read(whole())
	if board.Shelters != 12 {
		t.Errorf("the board holds %d shelter(s), want 12", board.Shelters)
	}
	if board.Open != 11 {
		t.Errorf("%d shelter(s) are in use, want 11: one was shut again", board.Open)
	}
	if board.Beds != 38300 {
		t.Errorf("the board holds %d bed(s), want 38300: a shut shelter's beds do "+
			"not count", board.Beds)
	}
	if board.Staying != 32990 {
		t.Errorf("%d people are staying, want 32990", board.Staying)
	}
	if board.Free != 5310 {
		t.Errorf("%d bed(s) are left, want 5310", board.Free)
	}
	if board.FillPermille != 861 {
		t.Errorf("the board is %d per mille full, want 861", board.FillPermille)
	}
	if board.Tight != 5 {
		t.Errorf("%d shelter(s) are tight, want 5", board.Tight)
	}
	if len(board.Lines) != 12 {
		t.Fatalf("the board lists %d line(s), want 12", len(board.Lines))
	}
}

func TestFullestIsFullestFirst(t *testing.T) {
	board := shelter.New(books(t)).Read(whole())
	rows := board.Fullest()
	if len(rows) != 11 {
		t.Fatalf("the fullest board holds %d row(s), want 11: a shut shelter is "+
			"not on it", len(rows))
	}
	if rows[0].ShelterID != "S-0011" {
		t.Errorf("the fullest shelter is %s, want S-0011: the board is fullest first",
			rows[0].ShelterID)
	}
	if rows[0].FillPermille != 976 {
		t.Errorf("S-0011 is %d per mille full, want 976", rows[0].FillPermille)
	}
	if last := rows[len(rows)-1]; last.ShelterID != "S-0005" {
		t.Errorf("the roomiest shelter is %s, want S-0005", last.ShelterID)
	}
	for i := 1; i < len(rows); i++ {
		if rows[i-1].FillPermille < rows[i].FillPermille {
			t.Fatalf("row %d (%d per mille) is emptier than row %d (%d per mille): "+
				"the board is not fullest first",
				i-1, rows[i-1].FillPermille, i, rows[i].FillPermille)
		}
	}
}

func TestRoomiestIsTheOtherDirection(t *testing.T) {
	board := shelter.New(books(t)).Read(whole())
	fullest := board.Fullest()
	roomiest := board.Roomiest()
	if len(roomiest) != len(fullest) {
		t.Fatalf("the two boards hold %d and %d row(s)", len(roomiest), len(fullest))
	}
	if roomiest[0].ShelterID == fullest[0].ShelterID {
		t.Fatalf("fullest first and roomiest first both start at %s",
			roomiest[0].ShelterID)
	}
	// Roomiest is about beds left, not about how full a shelter is: S-0002 has
	// 1880 beds free, more than any other, even though S-0005 is emptier by share.
	if roomiest[0].ShelterID != "S-0002" {
		t.Errorf("the roomiest shelter is %s, want S-0002", roomiest[0].ShelterID)
	}
	if roomiest[0].Free != 1880 {
		t.Errorf("S-0002 has %d bed(s) left, want 1880", roomiest[0].Free)
	}
	for i := 1; i < len(roomiest); i++ {
		if roomiest[i-1].Free < roomiest[i].Free {
			t.Fatalf("row %d (%d free) has less room than row %d (%d free)",
				i-1, roomiest[i-1].Free, i, roomiest[i].Free)
		}
	}
}

func TestTightLines(t *testing.T) {
	board := shelter.New(books(t)).Read(whole())
	tight := map[string]bool{}
	for _, one := range board.Lines {
		if one.Tight {
			tight[one.ShelterID] = true
		}
	}
	for _, id := range []string{"S-0011", "S-0003", "S-0004", "S-0001", "S-0006"} {
		if !tight[id] {
			t.Errorf("%s is not reported tight", id)
		}
	}
	for _, id := range []string{"S-0002", "S-0005", "S-0012"} {
		if tight[id] {
			t.Errorf("%s is reported tight", id)
		}
	}
}

func TestBoardOfOneCounty(t *testing.T) {
	terms := whole()
	terms.CountyID = "C-101"
	board := shelter.New(books(t)).Read(terms)
	if board.Shelters != 2 {
		t.Errorf("C-101 holds %d shelter(s), want 2", board.Shelters)
	}
	if board.Beds != 10200 || board.Staying != 8100 {
		t.Errorf("C-101 holds %d bed(s) with %d staying, want 10200 and 8100",
			board.Beds, board.Staying)
	}
	if board.FillPermille != 794 {
		t.Errorf("C-101 is %d per mille full, want 794", board.FillPermille)
	}
}

func TestGapsAreWorstFirst(t *testing.T) {
	rows := shelter.New(books(t)).Gaps(whole())
	if len(rows) != 14 {
		t.Fatalf("the gap board holds %d row(s), want 14: every county has a place "+
			"on it", len(rows))
	}
	if rows[0].CountyID != "C-201" {
		t.Errorf("the worst gap is %s, want C-201: the board is worst first",
			rows[0].CountyID)
	}
	if rows[0].Moved != 18200 || rows[0].Beds != 12500 || rows[0].Short != 5700 {
		t.Errorf("C-201 moved %d into %d bed(s) and is %d short, want 18200, 12500, 5700",
			rows[0].Moved, rows[0].Beds, rows[0].Short)
	}
	if rows[0].Covered {
		t.Errorf("C-201 is reported covered")
	}
	short := 0
	for i, one := range rows {
		if !one.Covered {
			short++
		}
		if i > 0 && rows[i-1].Short < one.Short {
			t.Fatalf("row %d (%d short) is milder than row %d (%d short)",
				i-1, rows[i-1].Short, i, one.Short)
		}
	}
	if short != 9 {
		t.Errorf("%d county(s) are short of beds, want 9", short)
	}
	if last := rows[len(rows)-1]; !last.Covered {
		t.Errorf("the last row (%s) is not covered", last.CountyID)
	}
}

func TestPlacePutsPeopleInTheRoomiestFirst(t *testing.T) {
	st := books(t)
	svc := shelter.New(st)
	used, err := svc.Place("C-101", 300)
	if err != nil {
		t.Fatalf("placing 300 people in C-101: %v", err)
	}
	if len(used) == 0 {
		t.Fatalf("placing 300 people used no shelter")
	}
	if used[0] != "S-0002" {
		t.Errorf("the first shelter used is %s, want S-0002: it has the most room",
			used[0])
	}
	one, err := st.Shelter("S-0002")
	if err != nil {
		t.Fatalf("read S-0002 back: %v", err)
	}
	if one.Staying != 4420 {
		t.Errorf("S-0002 now holds %d, want 4420", one.Staying)
	}
}

func TestPlaceSpillsOverIntoTheNextShelter(t *testing.T) {
	st := books(t)
	svc := shelter.New(st)
	// C-101 has 1880 free in S-0002 and 220 in S-0001, 2100 in all.
	used, err := svc.Place("C-101", 2000)
	if err != nil {
		t.Fatalf("placing 2000 people in C-101: %v", err)
	}
	if len(used) != 2 {
		t.Fatalf("placing 2000 people used %v, want two shelters", used)
	}
	first, err := st.Shelter("S-0002")
	if err != nil {
		t.Fatalf("read S-0002 back: %v", err)
	}
	if first.Free() != 0 {
		t.Errorf("S-0002 still has %d bed(s) left", first.Free())
	}
	second, err := st.Shelter("S-0001")
	if err != nil {
		t.Fatalf("read S-0001 back: %v", err)
	}
	if second.Staying != 4100 {
		t.Errorf("S-0001 now holds %d, want 4100", second.Staying)
	}
}

func TestPlaceRefusals(t *testing.T) {
	svc := shelter.New(books(t))
	if _, err := svc.Place("C-999", 10); err == nil {
		t.Errorf("placing people in a county that is not on the books came back")
	}
	if _, err := svc.Place("C-101", 0); err == nil {
		t.Errorf("placing nobody came back")
	}
	if _, err := svc.Place("C-101", -5); err == nil {
		t.Errorf("placing a negative number of people came back")
	}
	if _, err := svc.Place("C-101", 99999); err == nil {
		t.Errorf("placing more people than there are beds came back")
	}
	// C-301 has no shelter at all, which is a refusal and not a silent success.
	if _, err := svc.Place("C-301", 10); err == nil {
		t.Errorf("placing people in a county with no shelter came back")
	}
}
