// Package survey reads the survey book, which records who has been out to look at
// which county.
//
// The book answers two questions and they are not the same question. "Has anybody
// been to this county" is answered by whether the county has a place in the book.
// "Is there a survey to read" is answered by whether that place holds anything: a
// county that was checked and turned out to have nothing to report is filed with a
// place and nothing in it, on purpose, so that it can be told apart from a county
// nobody has been to. A reader that has established the first answer therefore
// still has to establish the second one before it reads a field off anything.
package survey

import (
	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/rank"
	"zaiqing/internal/scope"
	"zaiqing/internal/store"
)

// State is what the survey book says about one county.
type State string

// The three states a county can be in.
const (
	// StateUnvisited is a county nobody has been to.
	StateUnvisited State = "unvisited"
	// StateClear is a county that was checked and had nothing to report.
	StateClear State = "clear"
	// StateHit is a county that was checked and had something to report.
	StateHit State = "hit"
)

// stateNames pairs every state with its name.
var stateNames = map[State]string{
	StateUnvisited: "未核查",
	StateClear:     "已核查无灾情",
	StateHit:       "已核查有灾情",
}

// Name is the state's name.
func (s State) Name() string {
	if name, ok := stateNames[s]; ok {
		return name
	}
	return string(s)
}

// States lists every state, in the order the boards print them.
func States() []State {
	return []State{StateHit, StateClear, StateUnvisited}
}

// Service reads the survey book.
type Service struct {
	store *store.Store
}

// New builds a survey service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Line is what the survey book says about one county, as the boards print it.
type Line struct {
	CountyID string `json:"county_id"`
	Name     string `json:"name"`
	// People is how many people live there.
	People int `json:"people"`
	// State is what the book says.
	State string `json:"state"`
	// StateName is the state's name.
	StateName string `json:"state_name"`
	// Checked says whether the county has a place in the book at all.
	Checked bool `json:"checked"`
	// SurveyID is the survey's identifier, empty when there is nothing to read.
	SurveyID string `json:"survey_id"`
	// CheckedAt is when it was checked, empty when there is nothing to read.
	CheckedAt string `json:"checked_at"`
	// Actor is who checked it, empty when there is nothing to read.
	Actor string `json:"actor"`
	// Households is how many households were found to be hit.
	Households int `json:"households"`
	// Note is whatever the checker wrote down.
	Note string `json:"note"`
}

// Line reads what the survey book says about one county.
//
// A county with a place in the book but nothing in it is a county that was checked
// and had nothing to report: it is checked, and there is no survey to read, so the
// fields that come off a survey are left alone.
func (s *Service) Line(countyID string) (Line, error) {
	county, err := s.store.County(countyID)
	if err != nil {
		return Line{}, err
	}
	out := Line{
		CountyID:  county.ID,
		Name:      county.Name,
		People:    county.People,
		State:     string(StateUnvisited),
		StateName: StateUnvisited.Name(),
	}

	one, ok := s.store.SurveyOf(countyID)
	if !ok {
		return out, nil
	}
	out.Checked = true
	if one == nil {
		out.State = string(StateClear)
		out.StateName = StateClear.Name()
		return out, nil
	}

	out.State = string(StateHit)
	out.StateName = StateHit.Name()
	out.SurveyID = one.ID
	out.CheckedAt = model.Clock(one.CheckedAt)
	out.Actor = one.Actor
	out.Households = one.Households
	out.Note = one.Note
	return out, nil
}

// Board is the survey book over a query's terms.
type Board struct {
	Label string `json:"label"`
	Lines []Line `json:"lines"`
	// Counties is how many counties the board covers.
	Counties int `json:"counties"`
	// Checked is how many have a place in the book.
	Checked int `json:"checked"`
	// Hit is how many were checked and had something to report.
	Hit int `json:"hit"`
	// Clear is how many were checked and had nothing to report.
	Clear int `json:"clear"`
	// Unvisited is how many nobody has been to.
	Unvisited int `json:"unvisited"`
	// Households is how many households the surveys found between them.
	Households int `json:"households"`
	// CoverPermille is how many of the counties have been checked, per mille.
	CoverPermille int64 `json:"cover_permille"`
	// ByState counts the counties by state.
	ByState []StateCount `json:"by_state"`
}

// StateCount is how many counties are in one state.
type StateCount struct {
	State string `json:"state"`
	Name  string `json:"name"`
	N     int    `json:"n"`
}

// Read builds the survey book over a query's terms.
func (s *Service) Read(terms scope.Terms) (Board, error) {
	counties := s.store.ListCounties()
	out := Board{Label: terms.Label(), Lines: make([]Line, 0, len(counties))}
	by := map[State]int{}
	for _, county := range counties {
		if terms.CountyID != "" && county.ID != terms.CountyID {
			continue
		}
		line, err := s.Line(county.ID)
		if err != nil {
			return Board{}, err
		}
		out.Lines = append(out.Lines, line)
		out.Counties++
		by[State(line.State)]++
		if line.Checked {
			out.Checked++
		}
		out.Households += line.Households
	}
	out.Hit = by[StateHit]
	out.Clear = by[StateClear]
	out.Unvisited = by[StateUnvisited]
	if out.Counties > 0 {
		out.CoverPermille = int64(out.Checked) * 1000 / int64(out.Counties)
	}
	out.ByState = make([]StateCount, 0, len(States()))
	for _, state := range States() {
		out.ByState = append(out.ByState, StateCount{
			State: string(state), Name: state.Name(), N: by[state],
		})
	}
	return out, nil
}

// Biggest lists the counties with a survey to read, most households first then by
// identifier.
func (b Board) Biggest() []Line {
	out := make([]Line, 0, len(b.Lines))
	for _, one := range b.Lines {
		if one.State != string(StateHit) {
			continue
		}
		out = append(out, one)
	}
	rank.Worst(out, func(a, c Line) bool {
		if a.Households != c.Households {
			return a.Households < c.Households
		}
		return a.CountyID > c.CountyID
	})
	return out
}

// Missing lists the counties nobody has been to, by identifier.
func (b Board) Missing() []Line {
	out := make([]Line, 0, len(b.Lines))
	for _, one := range b.Lines {
		if one.State != string(StateUnvisited) {
			continue
		}
		out = append(out, one)
	}
	return out
}

// Clear lists the counties that were checked and had nothing to report, by
// identifier.
func (b Board) ClearLines() []Line {
	out := make([]Line, 0, len(b.Lines))
	for _, one := range b.Lines {
		if one.State != string(StateClear) {
			continue
		}
		out = append(out, one)
	}
	return out
}

// Households reads how many households a county's survey found.
//
// A county nobody has been to and a county that was checked and had nothing to
// report both have nothing to read, and both are refused rather than answered
// with a zero that would look like a real finding.
func (s *Service) Households(countyID string) (int, error) {
	line, err := s.Line(countyID)
	if err != nil {
		return 0, err
	}
	if line.State != string(StateHit) {
		return 0, errs.New(errs.CodeNoRows,
			"county %s has no survey to read: %s", countyID, line.StateName)
	}
	return line.Households, nil
}
