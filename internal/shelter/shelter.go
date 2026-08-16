// Package shelter reads the shelter book: how full each place is, how much room is
// left, and which counties have more people out of their homes than beds to put
// them in.
package shelter

import (
	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/rank"
	"zaiqing/internal/scope"
	"zaiqing/internal/store"
)

// Service reads the shelter book.
type Service struct {
	store *store.Store
}

// New builds a shelter service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Line is one shelter as the boards print it.
type Line struct {
	ShelterID string `json:"shelter_id"`
	CountyID  string `json:"county_id"`
	Name      string `json:"name"`
	Beds      int    `json:"beds"`
	Staying   int    `json:"staying"`
	Free      int    `json:"free"`
	// FillPermille is how full the shelter is, per mille.
	FillPermille int64 `json:"fill_permille"`
	// Closed says whether it has been closed again.
	Closed bool `json:"closed"`
	// Tight says whether it is more than nine tenths full.
	Tight bool `json:"tight"`
	// OpenedAt is when it opened.
	OpenedAt string `json:"opened_at"`
}

// Board is the shelter book over a county, or over every county.
type Board struct {
	Label string `json:"label"`
	Lines []Line `json:"lines"`
	// Shelters is how many shelters the board covers.
	Shelters int `json:"shelters"`
	// Open is how many are still open.
	Open int `json:"open"`
	// Beds is how many beds the open shelters have between them.
	Beds int `json:"beds"`
	// Staying is how many people are in them.
	Staying int `json:"staying"`
	// Free is how many beds are left.
	Free int `json:"free"`
	// FillPermille is how full the open shelters are between them, per mille.
	FillPermille int64 `json:"fill_permille"`
	// Tight is how many are more than nine tenths full.
	Tight int `json:"tight"`
}

// Read builds the shelter book over a query's terms.
func (s *Service) Read(terms scope.Terms) Board {
	rows := s.store.ListShelters(terms.CountyID)
	out := Board{Label: terms.Label(), Shelters: len(rows), Lines: make([]Line, 0, len(rows))}
	for _, one := range rows {
		line := Line{
			ShelterID: one.ID,
			CountyID:  one.CountyID,
			Name:      one.Name,
			Beds:      one.Beds,
			Staying:   one.Staying,
			Free:      one.Free(),
			Closed:    one.Closed,
			OpenedAt:  model.Stamp(one.OpenedAt),
		}
		if one.Beds > 0 && !one.Closed {
			line.FillPermille = int64(one.Staying) * 1000 / int64(one.Beds)
		}
		line.Tight = !one.Closed && line.FillPermille > 900
		out.Lines = append(out.Lines, line)
		if one.Closed {
			continue
		}
		out.Open++
		out.Beds += one.Beds
		out.Staying += one.Staying
		out.Free += one.Free()
		if line.Tight {
			out.Tight++
		}
	}
	if out.Beds > 0 {
		out.FillPermille = int64(out.Staying) * 1000 / int64(out.Beds)
	}
	return out
}

// Fullest lists the open shelters, fullest first and then by identifier.
func (b Board) Fullest() []Line {
	out := make([]Line, 0, len(b.Lines))
	for _, one := range b.Lines {
		if one.Closed {
			continue
		}
		out = append(out, one)
	}
	rank.Worst(out, func(a, c Line) bool {
		if a.FillPermille != c.FillPermille {
			return a.FillPermille < c.FillPermille
		}
		return a.ShelterID > c.ShelterID
	})
	return out
}

// Roomiest lists the open shelters, most room left first and then by identifier.
func (b Board) Roomiest() []Line {
	out := make([]Line, 0, len(b.Lines))
	for _, one := range b.Lines {
		if one.Closed {
			continue
		}
		out = append(out, one)
	}
	rank.Worst(out, func(a, c Line) bool {
		if a.Free != c.Free {
			return a.Free < c.Free
		}
		return a.ShelterID > c.ShelterID
	})
	return out
}

// Gap is how far one county is from having a bed for everyone it moved out.
type Gap struct {
	CountyID string `json:"county_id"`
	Name     string `json:"name"`
	// Moved is how many people the county's reports say were moved out.
	Moved int `json:"moved"`
	// Beds is how many beds its open shelters have.
	Beds int `json:"beds"`
	// Staying is how many people are in them.
	Staying int `json:"staying"`
	// Short is how many people have no bed, zero when there are enough.
	Short int `json:"short"`
	// Covered says whether there is a bed for everyone.
	Covered bool `json:"covered"`
}

// Gaps works out, county by county, whether there are beds for everyone moved
// out, worst short first and then by identifier.
func (s *Service) Gaps(terms scope.Terms) []Gap {
	counties := s.store.ListCounties()
	out := make([]Gap, 0, len(counties))
	for _, county := range counties {
		if terms.CountyID != "" && county.ID != terms.CountyID {
			continue
		}
		moved := 0
		for _, one := range s.store.ListReports(store.ReportFilter{
			EventID:  terms.EventID,
			CountyID: county.ID,
			From:     terms.Span.From,
			To:       terms.Span.To,
		}) {
			moved += one.Moved
		}
		gap := Gap{CountyID: county.ID, Name: county.Name, Moved: moved}
		for _, one := range s.store.ListShelters(county.ID) {
			if one.Closed {
				continue
			}
			gap.Beds += one.Beds
			gap.Staying += one.Staying
		}
		if moved > gap.Beds {
			gap.Short = moved - gap.Beds
		}
		gap.Covered = gap.Short == 0
		out = append(out, gap)
	}
	rank.Worst(out, func(a, b Gap) bool {
		if a.Short != b.Short {
			return a.Short < b.Short
		}
		return a.CountyID > b.CountyID
	})
	return out
}

// Place finds room for people in a county, filling the roomiest open shelter
// first.
func (s *Service) Place(countyID string, people int) ([]string, error) {
	if _, err := s.store.County(countyID); err != nil {
		return nil, err
	}
	if people <= 0 {
		return nil, errs.New(errs.CodeBadRequest, "placing %d people", people)
	}
	terms := scope.Terms{CountyID: countyID}
	board := s.Read(terms)
	left := people
	used := make([]string, 0, len(board.Lines))
	for _, one := range board.Roomiest() {
		if left == 0 {
			break
		}
		room := one.Free
		if room == 0 {
			continue
		}
		if room > left {
			room = left
		}
		if err := s.store.Take(one.ShelterID, room); err != nil {
			return used, err
		}
		used = append(used, one.ShelterID)
		left -= room
	}
	if left > 0 {
		return used, errs.New(errs.CodeConflict,
			"county %s is %d bed(s) short of taking %d people", countyID, left, people)
	}
	return used, nil
}
