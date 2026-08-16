// Package model holds what the ledger keeps and how each piece prints.
//
// Units are settled here so nothing downstream has to guess. Land is held in are,
// a hundred square metres each, and printed in hectares. Money is held in yuan and
// printed in ten thousands of yuan, rounded to the cent. Anything that reads like a
// share is held as parts per thousand and printed as a percentage with one decimal.
// Head counts are plain people. Days are calendar days, so two instants on the same
// local date are zero days apart.
package model

import (
	"sort"
	"strings"
	"time"
)

// Loc is the zone every instant in the ledger is written in.
var Loc = time.FixedZone("CST", 8*60*60)

// At builds a local instant, down to the minute.
func At(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, Loc)
}

// Day builds local midnight on a date.
func Day(year int, month time.Month, day int) time.Time {
	return At(year, month, day, 0, 0)
}

// Days counts calendar days from one instant to another.
//
// Two instants on the same local date are zero days apart, and counting backwards
// gives a negative answer.
func Days(from, to time.Time) int {
	a := from.In(Loc)
	b := to.In(Loc)
	one := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, Loc)
	two := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, Loc)
	return int(two.Sub(one) / (24 * time.Hour))
}

// Stamp prints the date of an instant, or a dash when there is none.
func Stamp(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(Loc).Format("2006-01-02")
}

// Clock prints an instant down to the minute, or a dash when there is none.
func Clock(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(Loc).Format("2006-01-02 15:04")
}

// Hectares prints an area held in are.
func Hectares(are int64) string {
	if are < 0 {
		return "-" + Hectares(-are)
	}
	return itoa(are/100) + "." + pad2(are%100) + "公顷"
}

// WanYuan prints money held in yuan, in ten thousands of yuan.
//
// The figure is rounded to the cent, so a sum below half a cent of ten thousand
// yuan prints as nothing rather than being dropped silently at a coarser step.
func WanYuan(yuan int64) string {
	if yuan < 0 {
		return "-" + WanYuan(-yuan)
	}
	cents := (yuan + 50) / 100
	return itoa(cents/100) + "." + pad2(cents%100) + "万元"
}

// Percent prints a share held as parts per thousand.
func Percent(permille int64) string {
	if permille < 0 {
		return "-" + Percent(-permille)
	}
	return itoa(permille/10) + "." + itoa(permille%10) + "%"
}

// Hazard says what sort of disaster an event is.
type Hazard string

// The hazards the ledger knows about.
const (
	HazardFlood     Hazard = "flood"
	HazardTyphoon   Hazard = "typhoon"
	HazardQuake     Hazard = "quake"
	HazardLandslide Hazard = "landslide"
	HazardDrought   Hazard = "drought"
	HazardHail      Hazard = "hail"
)

var hazardNames = map[Hazard]string{
	HazardFlood:     "洪涝",
	HazardTyphoon:   "台风",
	HazardQuake:     "地震",
	HazardLandslide: "滑坡",
	HazardDrought:   "干旱",
	HazardHail:      "冰雹",
}

// Hazards lists every hazard the ledger knows, in a settled order.
func Hazards() []Hazard {
	return []Hazard{
		HazardFlood, HazardTyphoon, HazardQuake,
		HazardLandslide, HazardDrought, HazardHail,
	}
}

// Name prints a hazard in Chinese, or the hazard itself when it is not one the
// ledger knows.
func (h Hazard) Name() string {
	if name, ok := hazardNames[h]; ok {
		return name
	}
	return string(h)
}

// Known reports whether the ledger knows this hazard.
func (h Hazard) Known() bool {
	_, ok := hazardNames[h]
	return ok
}

// Level is how severe a warning is.
type Level string

// The warning levels, mildest first.
const (
	LevelBlue   Level = "blue"
	LevelYellow Level = "yellow"
	LevelOrange Level = "orange"
	LevelRed    Level = "red"
)

var levelNames = map[Level]string{
	LevelBlue:   "蓝色",
	LevelYellow: "黄色",
	LevelOrange: "橙色",
	LevelRed:    "红色",
}

var levelRanks = map[Level]int{
	LevelBlue:   1,
	LevelYellow: 2,
	LevelOrange: 3,
	LevelRed:    4,
}

// Levels lists every warning level, mildest first.
func Levels() []Level {
	return []Level{LevelBlue, LevelYellow, LevelOrange, LevelRed}
}

// Name prints a level in Chinese, or the level itself when it is not one the
// ledger knows.
func (l Level) Name() string {
	if name, ok := levelNames[l]; ok {
		return name
	}
	return string(l)
}

// Rank is how severe a level is, one for the mildest, zero when unknown.
func (l Level) Rank() int { return levelRanks[l] }

// Known reports whether the ledger knows this level.
func (l Level) Known() bool {
	_, ok := levelRanks[l]
	return ok
}

// County is one division of the map.
type County struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Prefecture string `json:"prefecture"`
	// People is how many people usually live there.
	People int `json:"people"`
	// Farmland is how much farmland it has, in are.
	Farmland int64 `json:"farmland"`
	// Hilly says whether the county is mountainous, which slows a check down.
	Hilly bool `json:"hilly"`
}

// SortCounties settles a run of counties by identifier, in place.
func SortCounties(rows []County) {
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
}

// Event is one disaster.
type Event struct {
	ID     string `json:"id"`
	Hazard Hazard `json:"hazard"`
	Name   string `json:"name"`
	// OnsetAt is when the event began.
	OnsetAt time.Time `json:"onset_at"`
	// ClosedAt is when the event was closed out, absent while it runs on.
	ClosedAt time.Time `json:"closed_at"`
	// Counties is which counties the event reached.
	Counties []string `json:"counties"`
}

// Open reports whether the event has not been closed out.
func (e Event) Open() bool { return e.ClosedAt.IsZero() }

// Reaches reports whether the event reached a county.
func (e Event) Reaches(countyID string) bool {
	for _, one := range e.Counties {
		if one == countyID {
			return true
		}
	}
	return false
}

// Report is one county's filing about one event.
type Report struct {
	ID       string `json:"id"`
	EventID  string `json:"event_id"`
	CountyID string `json:"county_id"`
	// FiledAt is when the filing arrived.
	FiledAt time.Time `json:"filed_at"`
	Actor   string    `json:"actor"`
	// Affected is how many people the event reached.
	Affected int `json:"affected"`
	// Moved is how many of those were taken somewhere safe.
	Moved int `json:"moved"`
	// Dead is how many died.
	Dead int `json:"dead"`
	// Missing is how many are unaccounted for.
	Missing int `json:"missing"`
	// HousesDown is how many houses came down or were damaged.
	HousesDown int `json:"houses_down"`
	// CropArea is the farmland hit, in are.
	CropArea int64 `json:"crop_area"`
	// LossYuan is the direct economic loss, in yuan.
	LossYuan int64 `json:"loss_yuan"`
}

// Toll is the dead and the missing together.
func (r Report) Toll() int { return r.Dead + r.Missing }

// Warning is one warning that went out over a county.
type Warning struct {
	ID       string `json:"id"`
	EventID  string `json:"event_id"`
	CountyID string `json:"county_id"`
	Level    Level  `json:"level"`
	// IssuedAt is when the warning went out.
	IssuedAt time.Time `json:"issued_at"`
	// UntilAt is the instant the warning stops, not counted in.
	UntilAt time.Time `json:"until_at"`
	// Lifted says whether the warning was taken down early.
	Lifted bool `json:"lifted"`
}

// Live reports whether the warning is in force at an instant.
//
// The instant it went out counts, the instant it stops does not, and a warning
// that was taken down early is never in force.
func (w Warning) Live(at time.Time) bool {
	if w.Lifted {
		return false
	}
	return !at.Before(w.IssuedAt) && at.Before(w.UntilAt)
}

// Shelter is one place people were taken to.
type Shelter struct {
	ID       string `json:"id"`
	CountyID string `json:"county_id"`
	Name     string `json:"name"`
	// Beds is how many people it can hold.
	Beds int `json:"beds"`
	// Staying is how many are in it now.
	Staying int `json:"staying"`
	// OpenedAt is when it was opened.
	OpenedAt time.Time `json:"opened_at"`
	// Closed says whether it has been shut again.
	Closed bool `json:"closed"`
}

// Free is how many more people the shelter could take, none once it is shut.
func (s Shelter) Free() int {
	if s.Closed {
		return 0
	}
	if s.Staying >= s.Beds {
		return 0
	}
	return s.Beds - s.Staying
}

// Supply is one kind of relief material.
type Supply struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Unit string `json:"unit"`
	// Stock is how many units are on hand.
	Stock int `json:"stock"`
	// PerHead is how many units one sheltered person needs, zero when the need
	// does not go by head.
	PerHead int `json:"per_head"`
}

// Move is one dispatch of relief material to a county.
type Move struct {
	ID       string `json:"id"`
	SupplyID string `json:"supply_id"`
	CountyID string `json:"county_id"`
	// SentAt is when it went out.
	SentAt time.Time `json:"sent_at"`
	Count  int       `json:"count"`
}

// Survey is one check of a county on the ground.
type Survey struct {
	ID       string `json:"id"`
	CountyID string `json:"county_id"`
	// CheckedAt is when the check was made.
	CheckedAt time.Time `json:"checked_at"`
	Actor     string    `json:"actor"`
	// Households is how many households were looked at.
	Households int `json:"households"`
	// Note is what the check turned up.
	Note string `json:"note"`
}

// Table lays a head and a set of rows out in columns.
//
// Columns are padded to the widest cell measured the way a terminal shows it, a
// wide rune counting as two places, and two spaces separate one column from the
// next. The last column is never padded.
func Table(head []string, rows [][]string) string {
	width := make([]int, len(head))
	for i, cell := range head {
		width[i] = Shown(cell)
	}
	for _, row := range rows {
		for i, cell := range row {
			if i < len(width) && Shown(cell) > width[i] {
				width[i] = Shown(cell)
			}
		}
	}
	out := make([]string, 0, len(rows)+1)
	out = append(out, tableLine(head, width))
	for _, row := range rows {
		out = append(out, tableLine(row, width))
	}
	return strings.Join(out, "\n")
}

func tableLine(cells []string, width []int) string {
	parts := make([]string, 0, len(cells))
	for i, cell := range cells {
		if i == len(cells)-1 {
			parts = append(parts, cell)
			continue
		}
		pad := 0
		if i < len(width) {
			pad = width[i] - Shown(cell)
		}
		if pad < 0 {
			pad = 0
		}
		parts = append(parts, cell+strings.Repeat(" ", pad))
	}
	return strings.Join(parts, "  ")
}

// Shown is how many places a string takes when a terminal shows it, a wide rune
// counting as two.
func Shown(s string) int {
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

// itoa prints a whole number.
func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 20)
	for n > 0 {
		digits = append(digits, byte('0'+n%10))
		n /= 10
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return string(digits)
}

// pad2 prints a whole number below a hundred in two places.
func pad2(n int64) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}
