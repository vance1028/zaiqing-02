// Package report builds the boards the ledger prints.
//
// Every board is built through the work board in internal/trace, so the ledger can
// say what it is doing and how much of it is in flight. That also means the work
// board's count has to come back down: a board that is built and never marked
// finished uses up the room the next board needs.
package report

import (
	"context"

	"zaiqing/internal/errs"
	"zaiqing/internal/fan"
	"zaiqing/internal/intake"
	"zaiqing/internal/loss"
	"zaiqing/internal/model"
	"zaiqing/internal/rank"
	"zaiqing/internal/scope"
	"zaiqing/internal/shelter"
	"zaiqing/internal/store"
	"zaiqing/internal/survey"
	"zaiqing/internal/trace"
	"zaiqing/internal/warn"
)

// Service builds the boards.
type Service struct {
	store   *store.Store
	board   *trace.Board
	loss    *loss.Service
	warn    *warn.Service
	shelter *shelter.Service
	survey  *survey.Service
	fan     *fan.Service
	intake  *intake.Service
}

// New builds a report service.
func New(st *store.Store) *Service {
	return &Service{
		store:   st,
		board:   trace.New(),
		loss:    loss.New(st),
		warn:    warn.New(st),
		shelter: shelter.New(st),
		survey:  survey.New(st),
		fan:     fan.New(st),
		intake:  intake.New(st),
	}
}

// Board hands back the work board, so a caller can see what was built.
func (s *Service) Board() *trace.Board {
	return s.board
}

// Overview is the whole ledger at a glance.
type Overview struct {
	Label string `json:"label"`
	// Counties is how many counties the ledger covers.
	Counties int `json:"counties"`
	// Events is how many events it is following.
	Events int `json:"events"`
	// OpenEvents is how many of those are still open.
	OpenEvents int `json:"open_events"`
	// Reports is how many reports fall inside the span.
	Reports int `json:"reports"`
	// Reporting is how many counties filed anything.
	Reporting int `json:"reporting"`
	// Quiet is how many counties filed nothing.
	Quiet int `json:"quiet"`
	// Affected is how many people the disasters reached.
	Affected int `json:"affected"`
	// Moved is how many people were moved out.
	Moved int `json:"moved"`
	// Toll is how many people are dead or missing.
	Toll int `json:"toll"`
	// HousesDown is how many houses came down.
	HousesDown int `json:"houses_down"`
	// CropArea is how much cropland was hit, in are.
	CropArea int64 `json:"crop_area_are"`
	// LossYuan is the direct economic loss, in yuan.
	LossYuan int64 `json:"loss_yuan"`
	// Warnings is how many warnings fall inside the span.
	Warnings int `json:"warnings"`
	// LiveWarnings is how many are in force now.
	LiveWarnings int `json:"live_warnings"`
	// WorstLevel is the worst level in force now.
	WorstLevel string `json:"worst_level"`
	// Shelters is how many shelters are open.
	Shelters int `json:"shelters"`
	// Beds is how many beds they have between them.
	Beds int `json:"beds"`
	// Staying is how many people are in them.
	Staying int `json:"staying"`
	// ShelterFillPermille is how full they are between them, per mille.
	ShelterFillPermille int64 `json:"shelter_fill_permille"`
	// Checked is how many counties have been out to.
	Checked int `json:"checked"`
	// Hit is how many were checked and had something to report.
	Hit int `json:"hit"`
	// Clear is how many were checked and had nothing to report.
	Clear int `json:"clear"`
	// Unvisited is how many nobody has been to.
	Unvisited int `json:"unvisited"`
	// Refusals is how many reports do not fit the events they are about.
	Refusals int `json:"refusals"`
	// RefusalKinds is how many kinds of refusal there are.
	RefusalKinds int `json:"refusal_kinds"`
	// Short is how many counties have fewer beds than people moved out.
	Short int `json:"short"`
}

// Overview builds the whole ledger at a glance.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return Overview{}, err
	}
	counts := s.store.Counts()
	out := Overview{Label: terms.Label(), Counties: counts.Counties, Events: counts.Events}

	if err := s.board.Run("overview.events", func() error {
		for _, one := range s.store.ListEvents() {
			if one.Open() {
				out.OpenEvents++
			}
		}
		return nil
	}); err != nil {
		return Overview{}, err
	}

	if err := s.board.Run("overview.sweep", func() error {
		sweep, err := s.fan.Run(ctx)
		if err != nil {
			return err
		}
		out.Reports = sweep.Reports
		out.Reporting = sweep.Reporting
		out.Quiet = sweep.Quiet
		out.Affected = sweep.Affected
		out.Moved = sweep.Moved
		out.Toll = sweep.Toll
		out.LossYuan = sweep.LossYuan
		return nil
	}); err != nil {
		return Overview{}, err
	}

	if err := s.board.Run("overview.loss", func() error {
		sum := s.loss.Over(terms)
		out.HousesDown = sum.HousesDown
		out.CropArea = sum.CropArea
		return nil
	}); err != nil {
		return Overview{}, err
	}

	if err := s.board.Run("overview.warnings", func() error {
		roll, err := s.warn.Read(terms)
		if err != nil {
			return err
		}
		out.Warnings = roll.Warnings
		out.LiveWarnings = roll.Live
		out.WorstLevel = roll.Worst
		return nil
	}); err != nil {
		return Overview{}, err
	}

	if err := s.board.Run("overview.shelters", func() error {
		board := s.shelter.Read(terms)
		out.Shelters = board.Open
		out.Beds = board.Beds
		out.Staying = board.Staying
		out.ShelterFillPermille = board.FillPermille
		for _, gap := range s.shelter.Gaps(terms) {
			if !gap.Covered {
				out.Short++
			}
		}
		return nil
	}); err != nil {
		return Overview{}, err
	}

	if err := s.board.Run("overview.surveys", func() error {
		board, err := s.survey.Read(terms)
		if err != nil {
			return err
		}
		out.Checked = board.Checked
		out.Hit = board.Hit
		out.Clear = board.Clear
		out.Unvisited = board.Unvisited
		return nil
	}); err != nil {
		return Overview{}, err
	}

	audit := s.intake.Look()
	out.Refusals = len(audit.Refusals)
	out.RefusalKinds = audit.Kinds
	return out, nil
}

// EventLine is one event as the boards print it.
type EventLine struct {
	EventID  string `json:"event_id"`
	Hazard   string `json:"hazard"`
	Name     string `json:"name"`
	OnsetAt  string `json:"onset_at"`
	ClosedAt string `json:"closed_at"`
	Open     bool   `json:"open"`
	// Days is how many days the event has been running, or ran for.
	Days int `json:"days"`
	// Counties is how many counties it reached.
	Counties int `json:"counties"`
	// Reports is how many reports came in on it.
	Reports int `json:"reports"`
	// Affected is how many people it reached.
	Affected int `json:"affected"`
	// Toll is how many people are dead or missing.
	Toll int `json:"toll"`
	// LossYuan is what it cost, in yuan.
	LossYuan int64 `json:"loss_yuan"`
	// Warnings is how many warnings went out for it.
	Warnings int `json:"warnings"`
}

// EventBoard is every event the ledger is following.
type EventBoard struct {
	Label string      `json:"label"`
	Lines []EventLine `json:"lines"`
	// Events is how many events the board covers.
	Events int `json:"events"`
	// Open is how many are still open.
	Open int `json:"open"`
	// LossYuan is what they cost between them, in yuan.
	LossYuan int64 `json:"loss_yuan"`
}

// Events builds the board of every event.
func (s *Service) Events(ctx context.Context) (EventBoard, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return EventBoard{}, err
	}
	out := EventBoard{Label: terms.Label(), Lines: make([]EventLine, 0)}
	err = s.board.Run("events", func() error {
		now := s.store.Now()
		for _, one := range s.store.ListEvents() {
			if terms.EventID != "" && one.ID != terms.EventID {
				continue
			}
			end := now
			if !one.Open() {
				end = one.ClosedAt
			}
			rows := s.store.ListReports(store.ReportFilter{EventID: one.ID})
			sum := loss.Fold(rows)
			line := EventLine{
				EventID:  one.ID,
				Hazard:   one.Hazard.Name(),
				Name:     one.Name,
				OnsetAt:  model.Clock(one.OnsetAt),
				ClosedAt: model.Clock(one.ClosedAt),
				Open:     one.Open(),
				Days:     model.Days(one.OnsetAt, end),
				Counties: len(one.Counties),
				Reports:  sum.Reports,
				Affected: sum.Affected,
				Toll:     sum.Toll(),
				LossYuan: sum.LossYuan,
				Warnings: len(s.store.ListWarnings(store.WarningFilter{EventID: one.ID})),
			}
			out.Lines = append(out.Lines, line)
			out.Events++
			out.LossYuan += sum.LossYuan
			if one.Open() {
				out.Open++
			}
		}
		return nil
	})
	if err != nil {
		return EventBoard{}, err
	}
	return out, nil
}

// Worst lists the events, biggest loss first then by identifier.
func (b EventBoard) Worst() []EventLine {
	out := make([]EventLine, len(b.Lines))
	copy(out, b.Lines)
	rank.Worst(out, func(a, c EventLine) bool {
		if a.LossYuan != c.LossYuan {
			return a.LossYuan < c.LossYuan
		}
		return a.EventID > c.EventID
	})
	return out
}

// CountyBoard is the loss broken down by county.
type CountyBoard struct {
	Label  string       `json:"label"`
	Shares []loss.Share `json:"shares"`
	// LossYuan is what they cost between them, in yuan.
	LossYuan int64 `json:"loss_yuan"`
}

// Counties builds the loss broken down by county.
func (s *Service) Counties(ctx context.Context) (CountyBoard, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return CountyBoard{}, err
	}
	out := CountyBoard{Label: terms.Label()}
	err = s.board.Run("counties", func() error {
		out.Shares = s.loss.ByCounty(terms)
		for _, one := range out.Shares {
			out.LossYuan += one.LossYuan
		}
		return nil
	})
	if err != nil {
		return CountyBoard{}, err
	}
	return out, nil
}

// HazardBoard is the loss broken down by hazard.
type HazardBoard struct {
	Label  string       `json:"label"`
	Shares []loss.Share `json:"shares"`
	// LossYuan is what they cost between them, in yuan.
	LossYuan int64 `json:"loss_yuan"`
	// Kinds is how many hazards the board covers.
	Kinds int `json:"kinds"`
}

// Hazards builds the loss broken down by hazard.
func (s *Service) Hazards(ctx context.Context) (HazardBoard, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return HazardBoard{}, err
	}
	out := HazardBoard{Label: terms.Label()}
	err = s.board.Run("hazards", func() error {
		out.Shares = s.loss.ByHazard(terms)
		out.Kinds = len(out.Shares)
		for _, one := range out.Shares {
			out.LossYuan += one.LossYuan
		}
		return nil
	})
	if err != nil {
		return HazardBoard{}, err
	}
	return out, nil
}

// Warnings builds the warning book.
func (s *Service) Warnings(ctx context.Context) (warn.Roll, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return warn.Roll{}, err
	}
	var out warn.Roll
	err = s.board.Run("warnings", func() error {
		roll, err := s.warn.Read(terms)
		if err != nil {
			return err
		}
		out = roll
		return nil
	})
	if err != nil {
		return warn.Roll{}, err
	}
	return out, nil
}

// Shelters builds the shelter book.
func (s *Service) Shelters(ctx context.Context) (shelter.Board, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return shelter.Board{}, err
	}
	var out shelter.Board
	err = s.board.Run("shelters", func() error {
		out = s.shelter.Read(terms)
		return nil
	})
	if err != nil {
		return shelter.Board{}, err
	}
	return out, nil
}

// Gaps builds the bed shortfall board.
func (s *Service) Gaps(ctx context.Context) ([]shelter.Gap, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	var out []shelter.Gap
	err = s.board.Run("gaps", func() error {
		out = s.shelter.Gaps(terms)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Surveys builds the survey book.
func (s *Service) Surveys(ctx context.Context) (survey.Board, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return survey.Board{}, err
	}
	var out survey.Board
	err = s.board.Run("surveys", func() error {
		board, err := s.survey.Read(terms)
		if err != nil {
			return err
		}
		out = board
		return nil
	})
	if err != nil {
		return survey.Board{}, err
	}
	return out, nil
}

// Sweep builds the county-by-county sweep.
func (s *Service) Sweep(ctx context.Context) (fan.Sweep, error) {
	if _, err := scope.Read(ctx); err != nil {
		return fan.Sweep{}, err
	}
	var out fan.Sweep
	// The sweep is the one board built as a piece of work inside a piece of work,
	// so the work board has something to say about how long the outer one took.
	err := s.board.Run("sweep", func() error {
		return s.board.Run("sweep.pieces", func() error {
			sweep, err := s.fan.Run(ctx)
			if err != nil {
				return err
			}
			out = sweep
			return nil
		})
	})
	if err != nil {
		return fan.Sweep{}, err
	}
	return out, nil
}

// Audit builds the board of reports that do not fit.
func (s *Service) Audit(ctx context.Context) (intake.Audit, error) {
	if _, err := scope.Read(ctx); err != nil {
		return intake.Audit{}, err
	}
	var out intake.Audit
	err := s.board.Run("audit", func() error {
		out = s.intake.Look()
		return nil
	})
	if err != nil {
		return intake.Audit{}, err
	}
	return out, nil
}

// Card builds one county's card.
func (s *Service) Card(ctx context.Context, countyID string) (loss.Card, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return loss.Card{}, err
	}
	var out loss.Card
	err = s.board.Run("card."+countyID, func() error {
		card, err := s.loss.CountyCard(terms, countyID)
		if err != nil {
			return err
		}
		out = card
		return nil
	})
	if err != nil {
		return loss.Card{}, err
	}
	return out, nil
}

// Fold folds one event's reports into a summary.
func (s *Service) Fold(ctx context.Context, eventID string) (loss.Sum, error) {
	if _, err := scope.Read(ctx); err != nil {
		return loss.Sum{}, err
	}
	var out loss.Sum
	err := s.board.Run("fold."+eventID, func() error {
		sum, err := s.intake.Fold(eventID)
		if err != nil {
			return err
		}
		out = sum
		return nil
	})
	if err != nil {
		return loss.Sum{}, err
	}
	return out, nil
}

// RollLine is one county's line on the roll.
type RollLine struct {
	CountyID string `json:"county_id"`
	Name     string `json:"name"`
	State    string `json:"state"`
	Reports  int    `json:"reports"`
	Affected int    `json:"affected"`
	LossYuan int64  `json:"loss_yuan"`
}

// Roll is the whole roll, one board per county.
type Roll struct {
	Label string     `json:"label"`
	Lines []RollLine `json:"lines"`
	// Counties is how many counties the roll got through.
	Counties int `json:"counties"`
	// LossYuan is what they cost between them, in yuan.
	LossYuan int64 `json:"loss_yuan"`
}

// Roll builds one card per county, one after another.
//
// Every card goes through the work board, so a roll over the whole area is the
// plainest statement that the work board's count comes back down: the room the
// board allows is smaller than the number of counties, so a roll can only get
// through if each card is marked finished before the next one starts.
func (s *Service) Roll(ctx context.Context) (Roll, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return Roll{}, err
	}
	out := Roll{Label: terms.Label(), Lines: make([]RollLine, 0)}
	for _, county := range s.store.ListCounties() {
		if terms.CountyID != "" && county.ID != terms.CountyID {
			continue
		}
		card, err := s.Card(ctx, county.ID)
		if err != nil {
			return Roll{}, errs.Wrap(err, errs.CodeOf(err),
				"the roll stopped at county %s after %d card(s)", county.ID, out.Counties)
		}
		line, err := s.survey.Line(county.ID)
		if err != nil {
			return Roll{}, err
		}
		out.Lines = append(out.Lines, RollLine{
			CountyID: county.ID,
			Name:     county.Name,
			State:    line.StateName,
			Reports:  card.Sum.Reports,
			Affected: card.Sum.Affected,
			LossYuan: card.Sum.LossYuan,
		})
		out.Counties++
		out.LossYuan += card.Sum.LossYuan
	}
	return out, nil
}

// Work is what the work board has to say.
type Work struct {
	// Begun is how much work was marked begun.
	Begun int `json:"begun"`
	// Done is how much work was marked finished.
	Done int `json:"done"`
	// Live is how much is still in flight.
	Live int `json:"live"`
	// Peak is the most that was ever in flight at once.
	Peak int `json:"peak"`
	// Limit is how much may be in flight at once.
	Limit int `json:"limit"`
	// Idle says whether nothing is in flight.
	Idle bool `json:"idle"`
	// Balanced says whether everything that began was marked finished.
	Balanced bool `json:"balanced"`
	// Open is every piece of work that was never marked finished.
	Open []trace.Span `json:"open"`
	// Longest is the piece of work that took the most ticks.
	Longest string `json:"longest"`
	// LongestTicks is how many ticks that took.
	LongestTicks int64 `json:"longest_ticks"`
}

// Work reads what the work board has to say.
func (s *Service) Work() Work {
	out := Work{
		Begun:    s.board.Begun(),
		Done:     s.board.Done(),
		Live:     s.board.Live(),
		Peak:     s.board.Peak(),
		Limit:    s.board.Limit(),
		Idle:     s.board.Idle(),
		Balanced: s.board.Balanced(),
		Open:     s.board.Open(),
	}
	if longest, ok := s.board.Longest(); ok {
		out.Longest = longest.What
		out.LongestTicks = longest.Ticks()
	}
	return out
}
