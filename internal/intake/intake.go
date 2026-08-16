// Package intake checks what a county reported before the ledger acts on it, and
// folds a run of reports into one summary.
//
// Turning a refusal into the failure a caller gets is where the care goes. Two
// failures can be in play at the same time: reading the county a report came from
// can fail, and the check itself can refuse. Those are different failures and only
// one of them is the reason a report was refused, so the value handed to the
// wrapping verb has to be the check's own answer. Hand the wrong one over and the
// chain loses its bottom: the category is read off the bottom of the chain and the
// audit board groups the refusals by it.
package intake

import (
	"fmt"

	"zaiqing/internal/errs"
	"zaiqing/internal/loss"
	"zaiqing/internal/model"
	"zaiqing/internal/rank"
	"zaiqing/internal/store"
)

// Late is how many days after an event began a report may still come in.
const Late = 10

// Service checks and folds reports.
type Service struct {
	store *store.Store
}

// New builds an intake service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// check looks one report over against the event it is about and the county it came
// from.
//
// The failure it hands back carries the category the refusal belongs to.
func (s *Service) check(event model.Event, county model.County, one model.Report) error {
	if one.ID == "" {
		return errs.New(errs.CodeBadRequest, "a report with no identifier")
	}
	if one.EventID != event.ID {
		return errs.New(errs.CodeBadRequest,
			"report %s is about event %s, not %s", one.ID, one.EventID, event.ID)
	}
	if !event.Reaches(one.CountyID) {
		return errs.New(errs.CodeNotFound,
			"event %s never reached county %s", event.ID, one.CountyID)
	}
	if one.FiledAt.Before(event.OnsetAt) {
		return errs.New(errs.CodeConflict,
			"report %s was filed %s, before event %s began %s",
			one.ID, model.Stamp(one.FiledAt), event.ID, model.Stamp(event.OnsetAt))
	}
	if days := model.Days(event.OnsetAt, one.FiledAt); days > Late {
		return errs.New(errs.CodeStale,
			"report %s came in %d day(s) after event %s began, the limit is %d",
			one.ID, days, event.ID, Late)
	}
	if one.Affected > county.People {
		return errs.New(errs.CodeConflict,
			"report %s says %d people were reached in county %s, which holds %d",
			one.ID, one.Affected, county.ID, county.People)
	}
	if one.Moved > one.Affected {
		return errs.New(errs.CodeConflict,
			"report %s moved %d people out of the %d it reached",
			one.ID, one.Moved, one.Affected)
	}
	if one.CropArea > county.Farmland {
		return errs.New(errs.CodeConflict,
			"report %s says %s of cropland was hit in county %s, which has %s",
			one.ID, model.Hectares(one.CropArea), county.ID,
			model.Hectares(county.Farmland))
	}
	return nil
}

// Check looks one report over, reading the county it came from itself.
func (s *Service) Check(event model.Event, one model.Report) error {
	county, err := s.store.County(one.CountyID)
	if err != nil {
		return err
	}
	return s.check(event, county, one)
}

// Verdict looks one report over and turns the answer into what a caller gets.
//
// Reading the county the report came from is one failure, and the check refusing
// is another. Only the second is the reason a report was refused, so that is the
// one the chain carries: a caller reads the category off the bottom of the chain,
// so the bottom has to be the check's own answer.
func (s *Service) Verdict(event model.Event, one model.Report) error {
	county, read := s.store.County(one.CountyID)
	if read != nil {
		return errs.Wrap(read, errs.CodeNotFound,
			"the county report %s came from", one.ID)
	}
	bad := s.check(event, county, one)
	if bad == nil {
		return nil
	}
	return fmt.Errorf("report %s from %s does not fit: %w", one.ID, county.Name, bad)
}

// Fold folds every report on one event into a summary, stopping at the first
// report that does not fit.
//
// The refusal carries the check's own failure underneath it, so the caller can
// read the category off the bottom of the chain and say why folding stopped.
func (s *Service) Fold(eventID string) (loss.Sum, error) {
	event, err := s.store.Event(eventID)
	if err != nil {
		return loss.Sum{}, err
	}
	rows := s.store.ListReports(store.ReportFilter{EventID: eventID})
	out := loss.Sum{}
	seen := map[string]bool{}
	for _, one := range rows {
		if bad := s.Verdict(event, one); bad != nil {
			return loss.Sum{}, errs.Wrap(bad, errs.CodeConflict,
				"folding event %s stopped at county %s", eventID, one.CountyID)
		}
		out.Add(one)
		seen[one.CountyID] = true
	}
	out.Counties = len(seen)
	return out, nil
}

// Refusal is one report that did not fit, as the audit board prints it.
type Refusal struct {
	ReportID string `json:"report_id"`
	EventID  string `json:"event_id"`
	CountyID string `json:"county_id"`
	// Code is the category of the refusal, read off the bottom of the chain.
	Code string `json:"code"`
	// Why is what the refusal said.
	Why string `json:"why"`
	// Depth is how many failures the refusal's chain holds.
	Depth int `json:"depth"`
	// Stale says whether the refusal is a report that came in too late.
	Stale bool `json:"stale"`
}

// Audit is what looking every report over produced.
type Audit struct {
	// Reports is how many reports were looked over.
	Reports int `json:"reports"`
	// Fit is how many fitted.
	Fit int `json:"fit"`
	// Refusals is every report that did not fit, by identifier.
	Refusals []Refusal `json:"refusals"`
	// ByCode counts the refusals by category, most first.
	ByCode []errs.Count `json:"by_code"`
	// Kinds is how many distinct categories the refusals covered.
	Kinds int `json:"kinds"`
}

// Look looks every report on the books over.
func (s *Service) Look() Audit {
	out := Audit{Refusals: make([]Refusal, 0)}
	bad := make([]error, 0)
	for _, event := range s.store.ListEvents() {
		for _, one := range s.store.ListReports(store.ReportFilter{EventID: event.ID}) {
			out.Reports++
			why := s.Verdict(event, one)
			if why == nil {
				out.Fit++
				continue
			}
			out.Refusals = append(out.Refusals, Refusal{
				ReportID: one.ID,
				EventID:  event.ID,
				CountyID: one.CountyID,
				Code:     string(errs.CodeOf(errs.Deepest(why))),
				Why:      why.Error(),
				Depth:    errs.Depth(why),
				Stale:    errs.CodeOf(errs.Deepest(why)) == errs.CodeStale,
			})
			bad = append(bad, why)
		}
	}
	rank.Mildest(out.Refusals, func(a, b Refusal) bool { return a.ReportID < b.ReportID })
	out.ByCode = errs.Tally(bad)
	out.Kinds = errs.Kinds(bad)
	return out
}

// Take checks a report and files it.
func (s *Service) Take(one model.Report) error {
	event, err := s.store.Event(one.EventID)
	if err != nil {
		return err
	}
	if bad := s.Verdict(event, one); bad != nil {
		return errs.Wrap(bad, errs.CodeConflict,
			"taking a report on event %s from county %s", one.EventID, one.CountyID)
	}
	return s.store.PutReport(one)
}
