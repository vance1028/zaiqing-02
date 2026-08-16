// Package scope carries the terms of one query: which county, over what span,
// asked by whom, and whether the raw reports may be read.
//
// The terms travel on a context under a key of this package's own type, so no
// other layer can put a value where this one looks.
package scope

import (
	"context"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
)

// Window is how long one query may take.
const Window = 5 * time.Minute

// Span is a stretch of time a query covers.
type Span struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// Holds says whether an instant falls inside the span, the far end excluded.
func (s Span) Holds(at time.Time) bool {
	if at.Before(s.From) {
		return false
	}
	return at.Before(s.To)
}

// Days is how many calendar days the span covers.
func (s Span) Days() int {
	return model.Days(s.From, s.To)
}

// Fit reports whether the span makes sense.
func (s Span) Fit() error {
	if s.From.IsZero() || s.To.IsZero() {
		return errs.New(errs.CodeBadRequest, "a span with an open end")
	}
	if !s.From.Before(s.To) {
		return errs.New(errs.CodeBadRequest,
			"a span that ends at or before it starts: %s to %s",
			model.Stamp(s.From), model.Stamp(s.To))
	}
	return nil
}

// Back builds a span of the given number of days ending a day after an instant.
func Back(at time.Time, days int) Span {
	if days < 1 {
		days = 1
	}
	end := model.Day(at.In(model.Loc).Year(), at.In(model.Loc).Month(), at.In(model.Loc).Day()).
		AddDate(0, 0, 1)
	return Span{From: end.AddDate(0, 0, -days), To: end}
}

// Terms is everything one query is narrowed by.
type Terms struct {
	// CountyID narrows the query to one county, empty meaning the whole area.
	CountyID string `json:"county_id"`
	// EventID narrows the query to one event, empty meaning every event.
	EventID string `json:"event_id"`
	// Span is the stretch of time covered.
	Span Span `json:"span"`
	// Actor is who is asking, for the books.
	Actor string `json:"actor"`
	// Raw says whether the raw reports may be read.
	Raw bool `json:"raw"`
}

// Fit reports whether the terms make sense.
func (t Terms) Fit() error {
	if t.Actor == "" {
		return errs.New(errs.CodeNoScope, "a query with nobody asking")
	}
	return t.Span.Fit()
}

// Whole says whether the terms cover the whole area rather than one county.
func (t Terms) Whole() bool {
	return t.CountyID == ""
}

// Label prints what the terms cover.
func (t Terms) Label() string {
	where := "全域"
	if t.CountyID != "" {
		where = t.CountyID
	}
	which := ""
	if t.EventID != "" {
		which = " " + t.EventID
	}
	return where + which + " " + model.Stamp(t.Span.From) + "~" + model.Stamp(t.Span.To)
}

// key is this package's own context key type, so nothing else can collide.
type key struct{}

// Of builds the terms of a query and puts them on a context.
//
// The context comes back with a deadline on it and the cancel function that goes
// with that deadline comes back alongside it: the work has not been done yet, so
// the deadline must still be live when the caller starts reading.
func Of(ctx context.Context, countyID, eventID string, span Span, actor string, raw bool) (
	context.Context, context.CancelFunc, error,
) {
	terms := Terms{CountyID: countyID, EventID: eventID, Span: span, Actor: actor, Raw: raw}
	if err := terms.Fit(); err != nil {
		return nil, nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	held, cancel := context.WithTimeout(ctx, Window)
	return context.WithValue(held, key{}, terms), cancel, nil
}

// With puts terms on a context without a deadline, for callers that have their
// own.
func With(ctx context.Context, terms Terms) (context.Context, error) {
	if err := terms.Fit(); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, key{}, terms), nil
}

// Read takes the terms off a context.
func Read(ctx context.Context) (Terms, error) {
	if ctx == nil {
		return Terms{}, errs.New(errs.CodeNoScope, "a query with no context")
	}
	if err := ctx.Err(); err != nil {
		return Terms{}, errs.Wrap(err, errs.CodeNoScope, "the query was already over")
	}
	terms, ok := ctx.Value(key{}).(Terms)
	if !ok {
		return Terms{}, errs.New(errs.CodeNoScope, "a query with no terms on it")
	}
	if err := terms.Fit(); err != nil {
		return Terms{}, err
	}
	return terms, nil
}

// Narrow puts a shorter span on the terms already carried by a context.
func Narrow(ctx context.Context, span Span) (context.Context, error) {
	held, err := Read(ctx)
	if err != nil {
		return nil, err
	}
	held.Span = span
	return With(ctx, held)
}

// WithCounty puts another county on the terms already carried by a context.
func WithCounty(ctx context.Context, countyID string) (context.Context, error) {
	held, err := Read(ctx)
	if err != nil {
		return nil, err
	}
	held.CountyID = countyID
	return With(ctx, held)
}

// WithEvent puts another event on the terms already carried by a context.
func WithEvent(ctx context.Context, eventID string) (context.Context, error) {
	held, err := Read(ctx)
	if err != nil {
		return nil, err
	}
	held.EventID = eventID
	return With(ctx, held)
}
