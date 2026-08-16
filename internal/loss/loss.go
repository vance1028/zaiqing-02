// Package loss adds the reports up: how many people a disaster reached, how much
// came down, how much cropland was hit and what it all cost.
package loss

import (
	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/rank"
	"zaiqing/internal/scope"
	"zaiqing/internal/store"
)

// Service adds the reports up.
type Service struct {
	store *store.Store
}

// New builds a loss service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Sum is what a run of reports adds up to.
type Sum struct {
	// Reports is how many reports were added up.
	Reports int `json:"reports"`
	// Counties is how many distinct counties reported.
	Counties int `json:"counties"`
	// Affected is how many people the disaster reached.
	Affected int `json:"affected"`
	// Moved is how many people were moved out.
	Moved int `json:"moved"`
	// Dead is how many people died.
	Dead int `json:"dead"`
	// Missing is how many people are missing.
	Missing int `json:"missing"`
	// HousesDown is how many houses came down.
	HousesDown int `json:"houses_down"`
	// CropArea is how much cropland was hit, in are.
	CropArea int64 `json:"crop_area_are"`
	// LossYuan is the direct economic loss, in yuan.
	LossYuan int64 `json:"loss_yuan"`
}

// Toll is how many people the run accounts for as dead or missing.
func (s Sum) Toll() int {
	return s.Dead + s.Missing
}

// PerReport is the average loss per report, in yuan, rounded half up.
func (s Sum) PerReport() int64 {
	if s.Reports == 0 {
		return 0
	}
	return (s.LossYuan*2 + int64(s.Reports)) / (int64(s.Reports) * 2)
}

// PerAffected is the average loss per person reached, in yuan, rounded half up.
func (s Sum) PerAffected() int64 {
	if s.Affected == 0 {
		return 0
	}
	return (s.LossYuan*2 + int64(s.Affected)) / (int64(s.Affected) * 2)
}

// Add folds one report into the sum.
func (s *Sum) Add(one model.Report) {
	s.Reports++
	s.Affected += one.Affected
	s.Moved += one.Moved
	s.Dead += one.Dead
	s.Missing += one.Missing
	s.HousesDown += one.HousesDown
	s.CropArea += one.CropArea
	s.LossYuan += one.LossYuan
}

// Fold adds a run of reports up.
func Fold(rows []model.Report) Sum {
	out := Sum{}
	seen := map[string]bool{}
	for _, one := range rows {
		out.Add(one)
		seen[one.CountyID] = true
	}
	out.Counties = len(seen)
	return out
}

// Over adds up the reports a query's terms cover.
func (s *Service) Over(terms scope.Terms) Sum {
	return Fold(s.store.ListReports(store.ReportFilter{
		EventID:  terms.EventID,
		CountyID: terms.CountyID,
		From:     terms.Span.From,
		To:       terms.Span.To,
	}))
}

// Share is one part of a breakdown.
type Share struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	// Reports is how many reports fell into this part.
	Reports int `json:"reports"`
	// Affected is how many people this part reached.
	Affected int `json:"affected"`
	// LossYuan is what this part cost, in yuan.
	LossYuan int64 `json:"loss_yuan"`
	// SharePermille is this part's share of the whole loss, per mille.
	SharePermille int64 `json:"share_permille"`
}

// ByHazard breaks the loss down by hazard, biggest loss first then by key.
func (s *Service) ByHazard(terms scope.Terms) []Share {
	whole := int64(0)
	by := map[model.Hazard]*Share{}
	for _, event := range s.store.ListEvents() {
		if terms.EventID != "" && event.ID != terms.EventID {
			continue
		}
		rows := s.store.ListReports(store.ReportFilter{
			EventID:  event.ID,
			CountyID: terms.CountyID,
			From:     terms.Span.From,
			To:       terms.Span.To,
		})
		if len(rows) == 0 {
			continue
		}
		one, ok := by[event.Hazard]
		if !ok {
			one = &Share{Key: string(event.Hazard), Name: event.Hazard.Name()}
			by[event.Hazard] = one
		}
		sum := Fold(rows)
		one.Reports += sum.Reports
		one.Affected += sum.Affected
		one.LossYuan += sum.LossYuan
		whole += sum.LossYuan
	}
	out := make([]Share, 0, len(by))
	for _, hazard := range model.Hazards() {
		one, ok := by[hazard]
		if !ok {
			continue
		}
		if whole > 0 {
			one.SharePermille = one.LossYuan * 1000 / whole
		}
		out = append(out, *one)
	}
	rank.Worst(out, func(a, b Share) bool {
		if a.LossYuan != b.LossYuan {
			return a.LossYuan < b.LossYuan
		}
		return a.Key > b.Key
	})
	return out
}

// ByCounty breaks the loss down by county, biggest loss first then by key.
func (s *Service) ByCounty(terms scope.Terms) []Share {
	whole := int64(0)
	out := make([]Share, 0)
	for _, county := range s.store.ListCounties() {
		if terms.CountyID != "" && county.ID != terms.CountyID {
			continue
		}
		rows := s.store.ListReports(store.ReportFilter{
			EventID:  terms.EventID,
			CountyID: county.ID,
			From:     terms.Span.From,
			To:       terms.Span.To,
		})
		if len(rows) == 0 {
			continue
		}
		sum := Fold(rows)
		out = append(out, Share{
			Key:      county.ID,
			Name:     county.Name,
			Reports:  sum.Reports,
			Affected: sum.Affected,
			LossYuan: sum.LossYuan,
		})
		whole += sum.LossYuan
	}
	for i := range out {
		if whole > 0 {
			out[i].SharePermille = out[i].LossYuan * 1000 / whole
		}
	}
	rank.Worst(out, func(a, b Share) bool {
		if a.LossYuan != b.LossYuan {
			return a.LossYuan < b.LossYuan
		}
		return a.Key > b.Key
	})
	return out
}

// Card is one county's loss card over a query's terms.
type Card struct {
	CountyID string `json:"county_id"`
	Name     string `json:"name"`
	// People is how many people live there.
	People int `json:"people"`
	// Farmland is how much farmland it has, in are.
	Farmland int64 `json:"farmland_are"`
	Sum      Sum   `json:"sum"`
	// ReachPermille is how much of the county's population the disaster reached,
	// per mille.
	ReachPermille int64 `json:"reach_permille"`
	// CropPermille is how much of the county's farmland was hit, per mille.
	CropPermille int64 `json:"crop_permille"`
	// Checked says whether anybody has been to look.
	Checked bool `json:"checked"`
	// Households is how many households a survey found, when there is a survey.
	Households int `json:"households"`
	// Note is whatever the checker wrote down, empty when there is no survey.
	Note string `json:"note"`
}

// CountyCard builds one county's loss card.
func (s *Service) CountyCard(terms scope.Terms, countyID string) (Card, error) {
	county, err := s.store.County(countyID)
	if err != nil {
		return Card{}, err
	}
	held := terms
	held.CountyID = countyID
	sum := s.Over(held)
	out := Card{
		CountyID: county.ID,
		Name:     county.Name,
		People:   county.People,
		Farmland: county.Farmland,
		Sum:      sum,
		Checked:  s.store.Checked(countyID),
	}
	if county.People > 0 {
		out.ReachPermille = int64(sum.Affected) * 1000 / int64(county.People)
	}
	if county.Farmland > 0 {
		out.CropPermille = sum.CropArea * 1000 / county.Farmland
	}
	if survey, ok := s.store.Survey(countyID); ok {
		out.Households = survey.Households
		out.Note = survey.Note
	}
	return out, nil
}

// Heaviest lists the counties with any loss at all, biggest first.
func (s *Service) Heaviest(terms scope.Terms, most int) ([]Share, error) {
	rows := s.ByCounty(terms)
	if len(rows) == 0 {
		return nil, errs.New(errs.CodeNoRows, "no county reported over %s", terms.Label())
	}
	return rank.Top(rows, most), nil
}
