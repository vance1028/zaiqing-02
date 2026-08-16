package model_test

import (
	"strings"
	"testing"
	"time"

	"zaiqing/internal/model"
)

func TestHectares(t *testing.T) {
	cases := []struct {
		are  int64
		want string
	}{
		{0, "0.00公顷"},
		{1, "0.01公顷"},
		{99, "0.99公顷"},
		{100, "1.00公顷"},
		{12345, "123.45公顷"},
		{316000, "3160.00公顷"},
		{702600, "7026.00公顷"},
		{-12345, "-123.45公顷"},
	}
	for _, one := range cases {
		if got := model.Hectares(one.are); got != one.want {
			t.Errorf("%d are prints as %q, want %q", one.are, got, one.want)
		}
	}
}

func TestWanYuan(t *testing.T) {
	cases := []struct {
		yuan int64
		want string
	}{
		{0, "0.00万元"},
		{1, "0.00万元"},
		{50, "0.01万元"},
		{10000, "1.00万元"},
		{2322559, "232.26万元"},
		{479240000, "47924.00万元"},
		{-2322559, "-232.26万元"},
	}
	for _, one := range cases {
		if got := model.WanYuan(one.yuan); got != one.want {
			t.Errorf("%d yuan prints as %q, want %q", one.yuan, got, one.want)
		}
	}
}

func TestPercent(t *testing.T) {
	cases := []struct {
		permille int64
		want     string
	}{
		{0, "0.0%"},
		{1, "0.1%"},
		{285, "28.5%"},
		{861, "86.1%"},
		{1000, "100.0%"},
		{-861, "-86.1%"},
	}
	for _, one := range cases {
		if got := model.Percent(one.permille); got != one.want {
			t.Errorf("%d per mille prints as %q, want %q", one.permille, got, one.want)
		}
	}
}

func TestDaysAreCalendarDays(t *testing.T) {
	same := model.At(2026, time.August, 16, 1, 0)
	later := model.At(2026, time.August, 16, 23, 59)
	if got := model.Days(same, later); got != 0 {
		t.Errorf("two instants on the same day are %d day(s) apart, want 0", got)
	}
	next := model.At(2026, time.August, 17, 0, 1)
	if got := model.Days(same, next); got != 1 {
		t.Errorf("midnight to just after the next midnight is %d day(s), want 1", got)
	}
	if got := model.Days(model.Day(2026, time.July, 20), model.Day(2026, time.August, 16)); got != 27 {
		t.Errorf("20 July to 16 August is %d day(s), want 27", got)
	}
	if got := model.Days(next, same); got != -1 {
		t.Errorf("counting backwards gave %d, want -1", got)
	}
}

func TestStampAndClock(t *testing.T) {
	at := model.At(2026, time.August, 16, 18, 5)
	if got := model.Stamp(at); got != "2026-08-16" {
		t.Errorf("the day prints as %q", got)
	}
	if got := model.Clock(at); got != "2026-08-16 18:05" {
		t.Errorf("the instant prints as %q", got)
	}
	if got := model.Stamp(time.Time{}); got != "-" {
		t.Errorf("no instant prints as %q, want -", got)
	}
	if got := model.Clock(time.Time{}); got != "-" {
		t.Errorf("no instant prints as %q, want -", got)
	}
}

func TestHazardNames(t *testing.T) {
	if got := len(model.Hazards()); got != 6 {
		t.Fatalf("the ledger knows %d hazard(s), want 6", got)
	}
	want := map[model.Hazard]string{
		model.HazardFlood:     "洪涝",
		model.HazardTyphoon:   "台风",
		model.HazardQuake:     "地震",
		model.HazardLandslide: "滑坡",
		model.HazardDrought:   "干旱",
		model.HazardHail:      "冰雹",
	}
	for hazard, name := range want {
		if got := hazard.Name(); got != name {
			t.Errorf("%s prints as %q, want %q", hazard, got, name)
		}
		if !hazard.Known() {
			t.Errorf("%s is not known", hazard)
		}
	}
	other := model.Hazard("meteor")
	if other.Known() {
		t.Errorf("a hazard the ledger does not know is reported as known")
	}
	if got := other.Name(); got != "meteor" {
		t.Errorf("an unknown hazard prints as %q", got)
	}
}

func TestLevelRanks(t *testing.T) {
	levels := model.Levels()
	if len(levels) != 4 {
		t.Fatalf("the ledger knows %d level(s), want 4", len(levels))
	}
	for i := 1; i < len(levels); i++ {
		if levels[i-1].Rank() >= levels[i].Rank() {
			t.Errorf("%s ranks %d and %s ranks %d: the list is not mildest first",
				levels[i-1], levels[i-1].Rank(), levels[i], levels[i].Rank())
		}
	}
	if got := model.LevelRed.Name(); got != "红色" {
		t.Errorf("red prints as %q", got)
	}
	if got := model.LevelRed.Rank(); got != 4 {
		t.Errorf("red ranks %d, want 4", got)
	}
	other := model.Level("purple")
	if other.Known() || other.Rank() != 0 {
		t.Errorf("an unknown level is known or ranks %d", other.Rank())
	}
}

func TestEventOpenAndReaches(t *testing.T) {
	one := model.Event{
		ID: "E-01", Hazard: model.HazardFlood,
		OnsetAt:  model.At(2026, time.August, 9, 6, 0),
		Counties: []string{"C-101", "C-102"},
	}
	if !one.Open() {
		t.Errorf("an event with no closing time is not open")
	}
	if !one.Reaches("C-101") || !one.Reaches("C-102") {
		t.Errorf("the event does not reach the counties it lists")
	}
	if one.Reaches("C-999") {
		t.Errorf("the event reaches a county it does not list")
	}
	one.ClosedAt = model.At(2026, time.August, 15, 9, 0)
	if one.Open() {
		t.Errorf("an event with a closing time is still open")
	}
}

func TestWarningLive(t *testing.T) {
	one := model.Warning{
		IssuedAt: model.At(2026, time.August, 11, 18, 0),
		UntilAt:  model.At(2026, time.August, 17, 18, 0),
	}
	if !one.Live(model.At(2026, time.August, 16, 18, 0)) {
		t.Errorf("a warning inside its own stretch is not in force")
	}
	if one.Live(model.At(2026, time.August, 11, 17, 0)) {
		t.Errorf("a warning is in force before it went out")
	}
	if one.Live(model.At(2026, time.August, 17, 18, 0)) {
		t.Errorf("a warning is in force at the instant it stops")
	}
	one.Lifted = true
	if one.Live(model.At(2026, time.August, 16, 18, 0)) {
		t.Errorf("a lifted warning is still in force")
	}
}

func TestShelterFree(t *testing.T) {
	one := model.Shelter{Beds: 100, Staying: 40}
	if got := one.Free(); got != 60 {
		t.Errorf("a shelter of 100 with 40 in it has %d bed(s) left, want 60", got)
	}
	one.Staying = 100
	if got := one.Free(); got != 0 {
		t.Errorf("a full shelter has %d bed(s) left, want 0", got)
	}
	one.Staying = 40
	one.Closed = true
	if got := one.Free(); got != 0 {
		t.Errorf("a closed shelter has %d bed(s) left, want 0", got)
	}
}

func TestReportToll(t *testing.T) {
	one := model.Report{Dead: 3, Missing: 2}
	if got := one.Toll(); got != 5 {
		t.Errorf("three dead and two missing is a toll of %d, want 5", got)
	}
}

// shown is how wide a string prints, a wide rune counting as two, which is the
// rule the table lays its columns out by.
func shown(s string) int {
	n := 0
	for _, r := range s {
		if r > 0x2e80 {
			n += 2
			continue
		}
		n++
	}
	return n
}

func TestTableLinesTheColumnsUp(t *testing.T) {
	// The columns are laid out by display width, so the check is done on an
	// ASCII-only table where display width and byte length agree.
	out := model.Table(
		[]string{"id", "name", "loss"},
		[][]string{
			{"C-101", "linjiang", "8174"},
			{"C-1", "x", "1"},
		})
	lines := strings.Split(out, "\n")
	if len(lines) != 3 {
		t.Fatalf("the table has %d line(s), want 3:\n%s", len(lines), out)
	}
	at := make([]int, len(lines))
	for i, line := range lines {
		at[i] = strings.LastIndex(line, "  ") + 2
	}
	if at[0] != at[1] || at[1] != at[2] {
		t.Errorf("the last column starts at %v, which is not one place:\n%s", at, out)
	}
	if !strings.HasPrefix(lines[1], "C-101") {
		t.Errorf("the first row reads %q", lines[1])
	}
}

func TestTableCountsAWideRuneAsTwo(t *testing.T) {
	out := model.Table(
		[]string{"区县", "名称", "损失"},
		[][]string{
			{"C-101", "临江县", "8174.00万元"},
			{"C-1", "县", "1.00万元"},
		})
	lines := strings.Split(out, "\n")
	if len(lines) != 3 {
		t.Fatalf("the table has %d line(s), want 3:\n%s", len(lines), out)
	}
	// The last column of every line has to begin at the same display offset, which
	// is the whole point of padding by display width rather than by byte length.
	last := []string{"损失", "8174.00万元", "1.00万元"}
	at := make([]int, len(lines))
	for i, line := range lines {
		if !strings.HasSuffix(line, last[i]) {
			t.Fatalf("line %d does not end with %q: %q", i, last[i], line)
		}
		at[i] = shown(strings.TrimSuffix(line, last[i]))
	}
	if at[0] != at[1] || at[1] != at[2] {
		t.Errorf("the last column begins at display offsets %v, which is not one place:\n%s",
			at, out)
	}
	if !strings.Contains(lines[1], "临江县") {
		t.Errorf("the first row lost its name: %q", lines[1])
	}
	if !strings.HasSuffix(lines[2], "1.00万元") {
		t.Errorf("the second row's last column reads %q", lines[2])
	}
}

func TestSortCounties(t *testing.T) {
	rows := []model.County{{ID: "C-301"}, {ID: "C-101"}, {ID: "C-201"}}
	model.SortCounties(rows)
	want := []string{"C-101", "C-201", "C-301"}
	for i := range want {
		if rows[i].ID != want[i] {
			t.Fatalf("the counties came back as %v", rows)
		}
	}
}
