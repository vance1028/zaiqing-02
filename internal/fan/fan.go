// Package fan works every county out at once and puts the pieces back together.
//
// One goroutine per county keeps a whole-area sweep quick. The contract between
// the goroutines and the caller is a count: the caller reads exactly as many
// pieces off the channel as it started goroutines, so every goroutine has to send
// exactly one piece on every path it can take. A county that turns out to have
// nothing to report is still a piece - an empty one - because a goroutine that
// returns without sending leaves the caller waiting for a piece that is never
// coming.
package fan

import (
	"context"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/rank"
	"zaiqing/internal/scope"
	"zaiqing/internal/store"
)

// Service sweeps the counties.
type Service struct {
	store *store.Store
}

// New builds a fan service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Piece is what one county contributed to a sweep.
type Piece struct {
	CountyID string `json:"county_id"`
	Name     string `json:"name"`
	// Reports is how many reports the county filed over the span.
	Reports int `json:"reports"`
	// Affected is how many people its reports reached.
	Affected int `json:"affected"`
	// Moved is how many people its reports moved out.
	Moved int `json:"moved"`
	// Toll is how many dead or missing its reports account for.
	Toll int `json:"toll"`
	// LossYuan is what its reports cost, in yuan.
	LossYuan int64 `json:"loss_yuan"`
	// Warnings is how many warnings cover it over the span.
	Warnings int `json:"warnings"`
	// Live says whether a warning covering it is in force now.
	Live bool `json:"live"`
	// Checked says whether anybody has been to look.
	Checked bool `json:"checked"`
	// Quiet says whether the county reported nothing at all.
	Quiet bool `json:"quiet"`
}

// Sweep is what one pass over every county produced.
type Sweep struct {
	Label string `json:"label"`
	// Pieces is every county's contribution, by identifier.
	Pieces []Piece `json:"pieces"`
	// Counties is how many counties the sweep covered.
	Counties int `json:"counties"`
	// Reporting is how many of them filed anything.
	Reporting int `json:"reporting"`
	// Quiet is how many of them filed nothing.
	Quiet int `json:"quiet"`
	// Reports is the reports of every county added up.
	Reports int `json:"reports"`
	// Affected is the people reached, added up.
	Affected int `json:"affected"`
	// Moved is the people moved out, added up.
	Moved int `json:"moved"`
	// Toll is the dead or missing, added up.
	Toll int `json:"toll"`
	// LossYuan is the loss, added up, in yuan.
	LossYuan int64 `json:"loss_yuan"`
	// Named says whether every piece came back carrying its county.
	Named bool `json:"named"`
}

// Run works every county out at once.
//
// Every goroutine sends exactly one piece, an empty one included, and the caller
// reads exactly as many pieces as it started goroutines.
func (s *Service) Run(ctx context.Context) (Sweep, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return Sweep{}, err
	}
	counties := s.store.ListCounties()
	if terms.CountyID != "" {
		kept := make([]model.County, 0, 1)
		for _, one := range counties {
			if one.ID == terms.CountyID {
				kept = append(kept, one)
			}
		}
		if len(kept) == 0 {
			return Sweep{}, errs.New(errs.CodeNotFound,
				"county %s is not on the books", terms.CountyID)
		}
		counties = kept
	}

	out := Sweep{Label: terms.Label(), Counties: len(counties), Named: true}
	if len(counties) == 0 {
		out.Pieces = []Piece{}
		return out, nil
	}

	pieces := make(chan Piece, len(counties))
	for _, county := range counties {
		go func(county model.County) {
			rows := s.store.ListReports(store.ReportFilter{
				EventID:  terms.EventID,
				CountyID: county.ID,
				From:     terms.Span.From,
				To:       terms.Span.To,
			})
			if len(rows) == 0 {
				pieces <- s.quiet(county)
				return
			}
			pieces <- s.look(terms, county, rows)
		}(county)
	}

	got := make([]Piece, 0, len(counties))
	for i := 0; i < len(counties); i++ {
		got = append(got, <-pieces)
	}

	rank.Mildest(got, func(a, b Piece) bool { return a.CountyID < b.CountyID })
	out.Pieces = got
	for _, one := range got {
		if one.CountyID == "" {
			out.Named = false
		}
		out.Reports += one.Reports
		out.Affected += one.Affected
		out.Moved += one.Moved
		out.Toll += one.Toll
		out.LossYuan += one.LossYuan
		if one.Quiet {
			out.Quiet++
			continue
		}
		out.Reporting++
	}
	return out, nil
}

// quiet builds the piece of a county that reported nothing.
func (s *Service) quiet(county model.County) Piece {
	return Piece{
		CountyID: county.ID,
		Name:     county.Name,
		Checked:  s.store.Checked(county.ID),
		Quiet:    true,
	}
}

// look works out one county's contribution.
func (s *Service) look(terms scope.Terms, county model.County, rows []model.Report) Piece {
	out := Piece{
		CountyID: county.ID,
		Name:     county.Name,
		Reports:  len(rows),
		Checked:  s.store.Checked(county.ID),
	}
	for _, one := range rows {
		out.Affected += one.Affected
		out.Moved += one.Moved
		out.Toll += one.Toll()
		out.LossYuan += one.LossYuan
	}
	now := s.store.Now()
	for _, one := range s.store.ListWarnings(store.WarningFilter{
		EventID:  terms.EventID,
		CountyID: county.ID,
		From:     terms.Span.From,
		To:       terms.Span.To,
	}) {
		out.Warnings++
		if one.Live(now) {
			out.Live = true
		}
	}
	return out
}

// Busiest lists the counties that reported, most affected first then by
// identifier.
func (sw Sweep) Busiest() []Piece {
	out := make([]Piece, 0, len(sw.Pieces))
	for _, one := range sw.Pieces {
		if one.Quiet {
			continue
		}
		out = append(out, one)
	}
	rank.Worst(out, func(a, b Piece) bool {
		if a.Affected != b.Affected {
			return a.Affected < b.Affected
		}
		return a.CountyID > b.CountyID
	})
	return out
}

// Silent lists the counties that reported nothing, by identifier.
func (sw Sweep) Silent() []Piece {
	out := make([]Piece, 0, len(sw.Pieces))
	for _, one := range sw.Pieces {
		if !one.Quiet {
			continue
		}
		out = append(out, one)
	}
	return out
}

// Unchecked lists the counties that reported nothing and nobody has been to, by
// identifier.
func (sw Sweep) Unchecked() []Piece {
	out := make([]Piece, 0, len(sw.Pieces))
	for _, one := range sw.Pieces {
		if !one.Quiet || one.Checked {
			continue
		}
		out = append(out, one)
	}
	return out
}

// Total works the loss out over every county added up.
func (s *Service) Total(ctx context.Context) (int64, error) {
	sweep, err := s.Run(ctx)
	if err != nil {
		return 0, err
	}
	if !sweep.Named {
		return 0, errs.New(errs.CodeNoRows,
			"%d of %d county(s) never reported in", len(sweep.Pieces), sweep.Counties)
	}
	return sweep.LossYuan, nil
}
