// Package warn reads the warning book: what is in force, what expired without a
// report behind it, and how well the warnings matched what actually happened.
package warn

import (
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/rank"
	"zaiqing/internal/scope"
	"zaiqing/internal/store"
)

// Service reads the warning book.
type Service struct {
	store *store.Store
}

// New builds a warning service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Line is one warning as the boards print it.
type Line struct {
	WarningID string `json:"warning_id"`
	EventID   string `json:"event_id"`
	CountyID  string `json:"county_id"`
	Level     string `json:"level"`
	LevelRank int    `json:"level_rank"`
	IssuedAt  string `json:"issued_at"`
	UntilAt   string `json:"until_at"`
	// Live says whether the warning is in force now.
	Live bool `json:"live"`
	// Lifted says whether it was lifted early.
	Lifted bool `json:"lifted"`
	// Hours is how long it was meant to be in force.
	Hours int `json:"hours"`
	// Backed says whether a report came in from that county while it was in
	// force.
	Backed bool `json:"backed"`
}

// Roll is the whole warning book over a query's terms.
type Roll struct {
	Label string `json:"label"`
	Lines []Line `json:"lines"`
	// Warnings is how many warnings the roll covers.
	Warnings int `json:"warnings"`
	// Live is how many are in force now.
	Live int `json:"live"`
	// Lifted is how many were lifted early.
	Lifted int `json:"lifted"`
	// Backed is how many had a report behind them.
	Backed int `json:"backed"`
	// Empty is how many expired with no report behind them.
	Empty int `json:"empty"`
	// ByLevel counts the warnings by level, mildest first.
	ByLevel []LevelCount `json:"by_level"`
	// Worst is the worst level in force now, empty when nothing is.
	Worst string `json:"worst"`
	// HitPermille is how many of the warnings had a report behind them, per
	// mille.
	HitPermille int64 `json:"hit_permille"`
}

// LevelCount is how many warnings of one level the roll holds.
type LevelCount struct {
	Level string `json:"level"`
	Name  string `json:"name"`
	N     int    `json:"n"`
	Live  int    `json:"live"`
}

// Read builds the warning book over a query's terms.
func (s *Service) Read(terms scope.Terms) (Roll, error) {
	now := s.store.Now()
	rows := s.store.ListWarnings(store.WarningFilter{
		EventID:  terms.EventID,
		CountyID: terms.CountyID,
		From:     terms.Span.From,
		To:       terms.Span.To,
	})

	out := Roll{Label: terms.Label(), Warnings: len(rows), Lines: make([]Line, 0, len(rows))}
	byLevel := map[model.Level]*LevelCount{}
	for _, level := range model.Levels() {
		byLevel[level] = &LevelCount{Level: string(level), Name: level.Name()}
	}

	worst := 0
	for _, one := range rows {
		backed := s.backed(one)
		line := Line{
			WarningID: one.ID,
			EventID:   one.EventID,
			CountyID:  one.CountyID,
			Level:     string(one.Level),
			LevelRank: one.Level.Rank(),
			IssuedAt:  model.Clock(one.IssuedAt),
			UntilAt:   model.Clock(one.UntilAt),
			Live:      one.Live(now),
			Lifted:    one.Lifted,
			Hours:     int(one.UntilAt.Sub(one.IssuedAt).Hours()),
			Backed:    backed,
		}
		out.Lines = append(out.Lines, line)
		if count, ok := byLevel[one.Level]; ok {
			count.N++
			if line.Live {
				count.Live++
			}
		}
		if line.Live {
			out.Live++
			if one.Level.Rank() > worst {
				worst = one.Level.Rank()
				out.Worst = one.Level.Name()
			}
		}
		if one.Lifted {
			out.Lifted++
		}
		if backed {
			out.Backed++
			continue
		}
		if !line.Live && !one.Lifted {
			out.Empty++
		}
	}

	out.ByLevel = make([]LevelCount, 0, len(byLevel))
	for _, level := range model.Levels() {
		out.ByLevel = append(out.ByLevel, *byLevel[level])
	}
	if out.Warnings > 0 {
		out.HitPermille = int64(out.Backed) * 1000 / int64(out.Warnings)
	}
	return out, nil
}

// backed says whether a report came in from a warning's county while it was in
// force.
func (s *Service) backed(one model.Warning) bool {
	rows := s.store.ListReports(store.ReportFilter{
		EventID:  one.EventID,
		CountyID: one.CountyID,
		From:     one.IssuedAt,
		To:       one.UntilAt,
	})
	return len(rows) > 0
}

// Severe lists the warnings in force now, worst level first and then by
// identifier.
func (r Roll) Severe() []Line {
	out := make([]Line, 0, len(r.Lines))
	for _, one := range r.Lines {
		if !one.Live {
			continue
		}
		out = append(out, one)
	}
	rank.Worst(out, func(a, b Line) bool {
		if a.LevelRank != b.LevelRank {
			return a.LevelRank < b.LevelRank
		}
		return a.WarningID > b.WarningID
	})
	return out
}

// Unbacked lists the warnings that expired with nothing behind them, by
// identifier.
func (r Roll) Unbacked() []Line {
	out := make([]Line, 0, len(r.Lines))
	for _, one := range r.Lines {
		if one.Backed || one.Live || one.Lifted {
			continue
		}
		out = append(out, one)
	}
	return out
}

// Live reads one county's warning that is in force now, the worst of them when
// there is more than one.
func (s *Service) Live(countyID string) (model.Warning, error) {
	if _, err := s.store.County(countyID); err != nil {
		return model.Warning{}, err
	}
	now := s.store.Now()
	rows := s.store.ListWarnings(store.WarningFilter{CountyID: countyID})
	var best model.Warning
	found := false
	for _, one := range rows {
		if !one.Live(now) {
			continue
		}
		if !found || one.Level.Rank() > best.Level.Rank() {
			best = one
			found = true
		}
	}
	if !found {
		return model.Warning{}, errs.New(errs.CodeNoRows,
			"county %s has no warning in force", countyID)
	}
	return best, nil
}

// Expiring lists the warnings that stop being in force within the next so many
// hours, soonest first.
func (s *Service) Expiring(hours int) []Line {
	if hours < 0 {
		hours = 0
	}
	now := s.store.Now()
	edge := now.Add(time.Duration(hours) * time.Hour)
	rows := s.store.ListWarnings(store.WarningFilter{})
	out := make([]Line, 0, len(rows))
	for _, one := range rows {
		if !one.Live(now) {
			continue
		}
		if one.UntilAt.After(edge) {
			continue
		}
		out = append(out, Line{
			WarningID: one.ID,
			EventID:   one.EventID,
			CountyID:  one.CountyID,
			Level:     string(one.Level),
			LevelRank: one.Level.Rank(),
			IssuedAt:  model.Clock(one.IssuedAt),
			UntilAt:   model.Clock(one.UntilAt),
			Live:      true,
			Hours:     int(one.UntilAt.Sub(one.IssuedAt).Hours()),
			Backed:    s.backed(one),
		})
	}
	rank.Mildest(out, func(a, b Line) bool {
		if a.UntilAt != b.UntilAt {
			return a.UntilAt < b.UntilAt
		}
		return a.WarningID < b.WarningID
	})
	return out
}
