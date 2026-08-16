// Package store is the ledger's books, held in memory behind a read write lock.
//
// One thing about the survey book is worth saying out loud, because the rest of
// the ledger depends on it: a county that was checked and turned out to have
// nothing to report is filed with a place in the book and nothing in it. That is
// how "checked, nothing found" is told apart from "not checked yet" - the first
// has a place, the second does not. A reader therefore cannot go from "there is a
// place for this county" to "there is a survey to read": the place may be empty on
// purpose, and whether it holds anything has to be looked at before it is read.
package store

import (
	"sort"
	"sync"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
)

// Store is the books.
type Store struct {
	mu sync.RWMutex

	now time.Time

	counties  map[string]model.County
	events    map[string]model.Event
	reports   map[string]model.Report
	warnings  map[string]model.Warning
	shelters  map[string]model.Shelter
	supplies  map[string]model.Supply
	moves     map[string]model.Move
	surveys   map[string]*model.Survey
	countyIDs []string
	eventIDs  []string
}

// New builds empty books pinned to an instant.
func New(now time.Time) *Store {
	return &Store{
		now:      now,
		counties: map[string]model.County{},
		events:   map[string]model.Event{},
		reports:  map[string]model.Report{},
		warnings: map[string]model.Warning{},
		shelters: map[string]model.Shelter{},
		supplies: map[string]model.Supply{},
		moves:    map[string]model.Move{},
		surveys:  map[string]*model.Survey{},
	}
}

// Now is the instant the books are pinned to.
func (s *Store) Now() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.now
}

// PutCounty files a county.
func (s *Store) PutCounty(one model.County) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a county with no identifier")
	}
	if one.People < 0 {
		return errs.New(errs.CodeBadRequest, "county %s with %d people", one.ID, one.People)
	}
	if _, ok := s.counties[one.ID]; !ok {
		s.countyIDs = append(s.countyIDs, one.ID)
		sort.Strings(s.countyIDs)
	}
	s.counties[one.ID] = one
	return nil
}

// County reads one county.
func (s *Store) County(id string) (model.County, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	one, ok := s.counties[id]
	if !ok {
		return model.County{}, errs.New(errs.CodeNotFound, "county %s is not on the books", id)
	}
	return one, nil
}

// ListCounties lists every county, by identifier.
func (s *Store) ListCounties() []model.County {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.County, 0, len(s.countyIDs))
	for _, id := range s.countyIDs {
		out = append(out, s.counties[id])
	}
	return out
}

// CountyIDs lists every county's identifier, in order.
func (s *Store) CountyIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, len(s.countyIDs))
	copy(out, s.countyIDs)
	return out
}

// PutEvent files an event.
func (s *Store) PutEvent(one model.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "an event with no identifier")
	}
	if !one.Hazard.Known() {
		return errs.New(errs.CodeBadRequest, "event %s with hazard %q", one.ID, one.Hazard)
	}
	if one.OnsetAt.IsZero() {
		return errs.New(errs.CodeBadRequest, "event %s with no onset", one.ID)
	}
	if _, ok := s.events[one.ID]; !ok {
		s.eventIDs = append(s.eventIDs, one.ID)
		sort.Strings(s.eventIDs)
	}
	s.events[one.ID] = one
	return nil
}

// Event reads one event.
func (s *Store) Event(id string) (model.Event, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	one, ok := s.events[id]
	if !ok {
		return model.Event{}, errs.New(errs.CodeNotFound, "event %s is not on the books", id)
	}
	return one, nil
}

// ListEvents lists every event, newest onset first and then by identifier.
func (s *Store) ListEvents() []model.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Event, 0, len(s.eventIDs))
	for _, id := range s.eventIDs {
		out = append(out, s.events[id])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].OnsetAt.Equal(out[j].OnsetAt) {
			return out[i].OnsetAt.After(out[j].OnsetAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// PutReport files a report.
func (s *Store) PutReport(one model.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putReport(one)
}

// putReport files a report, the lock already being held.
func (s *Store) putReport(one model.Report) error {
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a report with no identifier")
	}
	if _, ok := s.events[one.EventID]; !ok {
		return errs.New(errs.CodeNotFound, "event %s is not on the books", one.EventID)
	}
	if _, ok := s.counties[one.CountyID]; !ok {
		return errs.New(errs.CodeNotFound, "county %s is not on the books", one.CountyID)
	}
	if one.FiledAt.IsZero() {
		return errs.New(errs.CodeBadRequest, "report %s with no filing time", one.ID)
	}
	if one.Affected < 0 || one.Moved < 0 || one.Dead < 0 || one.Missing < 0 {
		return errs.New(errs.CodeBadRequest, "report %s with a negative head count", one.ID)
	}
	s.reports[one.ID] = one
	return nil
}

// Report reads one report.
func (s *Store) Report(id string) (model.Report, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	one, ok := s.reports[id]
	if !ok {
		return model.Report{}, errs.New(errs.CodeNotFound, "report %s is not on the books", id)
	}
	return one, nil
}

// ReportFilter narrows a run over the reports.
type ReportFilter struct {
	EventID  string
	CountyID string
	From     time.Time
	To       time.Time
}

// ListReports lists the reports that match, newest first and then by identifier.
func (s *Store) ListReports(f ReportFilter) []model.Report {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Report, 0, len(s.reports))
	for _, one := range s.reports {
		if f.EventID != "" && one.EventID != f.EventID {
			continue
		}
		if f.CountyID != "" && one.CountyID != f.CountyID {
			continue
		}
		if !f.From.IsZero() && one.FiledAt.Before(f.From) {
			continue
		}
		if !f.To.IsZero() && !one.FiledAt.Before(f.To) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].FiledAt.Equal(out[j].FiledAt) {
			return out[i].FiledAt.After(out[j].FiledAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// PutWarning files a warning.
func (s *Store) PutWarning(one model.Warning) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a warning with no identifier")
	}
	if !one.Level.Known() {
		return errs.New(errs.CodeBadRequest, "warning %s with level %q", one.ID, one.Level)
	}
	if _, ok := s.counties[one.CountyID]; !ok {
		return errs.New(errs.CodeNotFound, "county %s is not on the books", one.CountyID)
	}
	if one.IssuedAt.IsZero() || one.UntilAt.IsZero() {
		return errs.New(errs.CodeBadRequest, "warning %s with an open end", one.ID)
	}
	if !one.IssuedAt.Before(one.UntilAt) {
		return errs.New(errs.CodeBadRequest,
			"warning %s stops at or before it starts", one.ID)
	}
	s.warnings[one.ID] = one
	return nil
}

// WarningFilter narrows a run over the warnings.
type WarningFilter struct {
	EventID  string
	CountyID string
	From     time.Time
	To       time.Time
}

// ListWarnings lists the warnings that match, newest issue first then by
// identifier.
func (s *Store) ListWarnings(f WarningFilter) []model.Warning {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Warning, 0, len(s.warnings))
	for _, one := range s.warnings {
		if f.EventID != "" && one.EventID != f.EventID {
			continue
		}
		if f.CountyID != "" && one.CountyID != f.CountyID {
			continue
		}
		if !f.From.IsZero() && one.IssuedAt.Before(f.From) {
			continue
		}
		if !f.To.IsZero() && !one.IssuedAt.Before(f.To) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].IssuedAt.Equal(out[j].IssuedAt) {
			return out[i].IssuedAt.After(out[j].IssuedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// PutShelter files a shelter.
func (s *Store) PutShelter(one model.Shelter) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putShelter(one)
}

// putShelter files a shelter, the lock already being held.
func (s *Store) putShelter(one model.Shelter) error {
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a shelter with no identifier")
	}
	if _, ok := s.counties[one.CountyID]; !ok {
		return errs.New(errs.CodeNotFound, "county %s is not on the books", one.CountyID)
	}
	if one.Beds <= 0 {
		return errs.New(errs.CodeBadRequest, "shelter %s with %d bed(s)", one.ID, one.Beds)
	}
	if one.Staying < 0 {
		return errs.New(errs.CodeBadRequest, "shelter %s with %d staying", one.ID, one.Staying)
	}
	if one.Staying > one.Beds {
		return errs.New(errs.CodeConflict,
			"shelter %s holds %d people in %d bed(s)", one.ID, one.Staying, one.Beds)
	}
	s.shelters[one.ID] = one
	return nil
}

// Shelter reads one shelter.
func (s *Store) Shelter(id string) (model.Shelter, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	one, ok := s.shelters[id]
	if !ok {
		return model.Shelter{}, errs.New(errs.CodeNotFound, "shelter %s is not on the books", id)
	}
	return one, nil
}

// ListShelters lists the shelters of a county, or of every county when the county
// is empty, by identifier.
func (s *Store) ListShelters(countyID string) []model.Shelter {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Shelter, 0, len(s.shelters))
	for _, one := range s.shelters {
		if countyID != "" && one.CountyID != countyID {
			continue
		}
		out = append(out, one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Take moves people into a shelter.
func (s *Store) Take(shelterID string, people int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	one, ok := s.shelters[shelterID]
	if !ok {
		return errs.New(errs.CodeNotFound, "shelter %s is not on the books", shelterID)
	}
	if one.Closed {
		return errs.New(errs.CodeConflict, "shelter %s is closed", shelterID)
	}
	if people <= 0 {
		return errs.New(errs.CodeBadRequest, "moving %d people in", people)
	}
	if one.Free() < people {
		return errs.New(errs.CodeConflict,
			"shelter %s has %d bed(s) left and %d people to take",
			shelterID, one.Free(), people)
	}
	one.Staying += people
	return s.putShelter(one)
}

// PutSupply files a kind of relief material.
func (s *Store) PutSupply(one model.Supply) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a supply with no identifier")
	}
	if one.Stock < 0 {
		return errs.New(errs.CodeBadRequest, "supply %s with %d on hand", one.ID, one.Stock)
	}
	if one.PerHead < 0 {
		return errs.New(errs.CodeBadRequest, "supply %s with %d per head", one.ID, one.PerHead)
	}
	s.supplies[one.ID] = one
	return nil
}

// Supply reads one kind of relief material.
func (s *Store) Supply(id string) (model.Supply, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	one, ok := s.supplies[id]
	if !ok {
		return model.Supply{}, errs.New(errs.CodeNotFound, "supply %s is not on the books", id)
	}
	return one, nil
}

// ListSupplies lists every kind of relief material, by identifier.
func (s *Store) ListSupplies() []model.Supply {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Supply, 0, len(s.supplies))
	for _, one := range s.supplies {
		out = append(out, one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PutMove files a dispatch of relief material.
func (s *Store) PutMove(one model.Move) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a dispatch with no identifier")
	}
	if _, ok := s.supplies[one.SupplyID]; !ok {
		return errs.New(errs.CodeNotFound, "supply %s is not on the books", one.SupplyID)
	}
	if _, ok := s.counties[one.CountyID]; !ok {
		return errs.New(errs.CodeNotFound, "county %s is not on the books", one.CountyID)
	}
	if one.Count <= 0 {
		return errs.New(errs.CodeBadRequest, "dispatch %s of %d", one.ID, one.Count)
	}
	s.moves[one.ID] = one
	return nil
}

// ListMoves lists the dispatches of a county, or of every county when the county
// is empty, newest first then by identifier.
func (s *Store) ListMoves(countyID string) []model.Move {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Move, 0, len(s.moves))
	for _, one := range s.moves {
		if countyID != "" && one.CountyID != countyID {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].SentAt.Equal(out[j].SentAt) {
			return out[i].SentAt.After(out[j].SentAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// MarkChecked files a county as checked with nothing to report.
//
// The county gets a place in the survey book and nothing in it, which is how the
// ledger says "somebody went and there was nothing there".
func (s *Store) MarkChecked(countyID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.counties[countyID]; !ok {
		return errs.New(errs.CodeNotFound, "county %s is not on the books", countyID)
	}
	s.surveys[countyID] = nil
	return nil
}

// PutSurvey files a survey of a county.
func (s *Store) PutSurvey(one model.Survey) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a survey with no identifier")
	}
	if _, ok := s.counties[one.CountyID]; !ok {
		return errs.New(errs.CodeNotFound, "county %s is not on the books", one.CountyID)
	}
	if one.CheckedAt.IsZero() {
		return errs.New(errs.CodeBadRequest, "survey %s with no time", one.ID)
	}
	if one.Households < 0 {
		return errs.New(errs.CodeBadRequest,
			"survey %s with %d household(s)", one.ID, one.Households)
	}
	kept := one
	s.surveys[one.CountyID] = &kept
	return nil
}

// Checked says whether a county has been checked at all.
func (s *Store) Checked(countyID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.surveys[countyID]
	return ok
}

// Survey hands back a county's survey and whether there is one to read.
//
// A county that was checked and had nothing to report has a place in the book and
// nothing in it, so this answers false for it just as it does for a county nobody
// has been to. Checked tells those two apart.
func (s *Store) Survey(countyID string) (model.Survey, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	one, ok := s.surveys[countyID]
	if !ok || one == nil {
		return model.Survey{}, false
	}
	return *one, true
}

// SurveyOf hands back the place a county has in the survey book, and whether the
// county has a place at all.
//
// The place may be empty. A county that was checked and had nothing to report has
// a place in the book and nothing in it, so the pointer handed back is nil even
// though the second answer is true: "there is a place for this county" and "there
// is a survey to read" are two different questions, and the caller has to ask the
// second one before reading anything.
func (s *Store) SurveyOf(countyID string) (*model.Survey, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	one, ok := s.surveys[countyID]
	return one, ok
}

// CheckedIDs lists every county that has been checked, in order.
func (s *Store) CheckedIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.surveys))
	for id := range s.surveys {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Counts is how much the books hold.
type Counts struct {
	Counties int `json:"counties"`
	Events   int `json:"events"`
	Reports  int `json:"reports"`
	Warnings int `json:"warnings"`
	Shelters int `json:"shelters"`
	Supplies int `json:"supplies"`
	Moves    int `json:"moves"`
	Checked  int `json:"checked"`
	Surveys  int `json:"surveys"`
}

// Counts reads how much the books hold.
func (s *Store) Counts() Counts {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := Counts{
		Counties: len(s.counties),
		Events:   len(s.events),
		Reports:  len(s.reports),
		Warnings: len(s.warnings),
		Shelters: len(s.shelters),
		Supplies: len(s.supplies),
		Moves:    len(s.moves),
		Checked:  len(s.surveys),
	}
	for _, one := range s.surveys {
		if one != nil {
			out.Surveys++
		}
	}
	return out
}
