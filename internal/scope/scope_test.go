package scope_test

import (
	"context"
	"testing"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/scope"
)

func now() time.Time { return model.At(2026, time.August, 16, 18, 0) }

func TestBackBuildsAWholeDaySpan(t *testing.T) {
	span := scope.Back(now(), 30)
	if got := model.Stamp(span.From); got != "2026-07-18" {
		t.Errorf("thirty days back starts %q, want 2026-07-18", got)
	}
	if got := model.Stamp(span.To); got != "2026-08-17" {
		t.Errorf("thirty days back ends %q, want 2026-08-17", got)
	}
	if got := span.Days(); got != 30 {
		t.Errorf("the span covers %d day(s), want 30", got)
	}
	if err := span.Fit(); err != nil {
		t.Errorf("a thirty day span does not fit: %v", err)
	}
	if got := scope.Back(now(), 0).Days(); got != 1 {
		t.Errorf("a span of no days covers %d day(s), want 1", got)
	}
}

func TestSpanHolds(t *testing.T) {
	span := scope.Back(now(), 30)
	if !span.Holds(model.At(2026, time.August, 16, 18, 0)) {
		t.Errorf("the span does not hold the instant it was built from")
	}
	if !span.Holds(span.From) {
		t.Errorf("the span does not hold its own near end")
	}
	if span.Holds(span.To) {
		t.Errorf("the span holds its own far end")
	}
	if span.Holds(model.At(2026, time.July, 17, 23, 0)) {
		t.Errorf("the span holds an instant before it starts")
	}
}

func TestSpanRefusals(t *testing.T) {
	if err := (scope.Span{}).Fit(); err == nil {
		t.Errorf("a span with no ends fits")
	}
	open := scope.Span{From: now()}
	if err := open.Fit(); err == nil {
		t.Errorf("a span with an open far end fits")
	}
	back := scope.Span{From: now(), To: now().AddDate(0, 0, -1)}
	if err := back.Fit(); err == nil {
		t.Errorf("a span that ends before it starts fits")
	} else if got := errs.CodeOf(err); got != errs.CodeBadRequest {
		t.Errorf("a backwards span gave %s, want BAD_REQUEST", got)
	}
	same := scope.Span{From: now(), To: now()}
	if err := same.Fit(); err == nil {
		t.Errorf("a span with no width fits")
	}
}

func TestTermsFitAndLabel(t *testing.T) {
	span := scope.Back(now(), 30)
	whole := scope.Terms{Span: span, Actor: "test"}
	if err := whole.Fit(); err != nil {
		t.Errorf("terms over the whole area do not fit: %v", err)
	}
	if !whole.Whole() {
		t.Errorf("terms with no county are not over the whole area")
	}
	if got := whole.Label(); got != "全域 2026-07-18~2026-08-17" {
		t.Errorf("the terms read %q", got)
	}
	one := scope.Terms{CountyID: "C-101", EventID: "E-2602", Span: span, Actor: "test"}
	if one.Whole() {
		t.Errorf("terms with a county are over the whole area")
	}
	if got := one.Label(); got != "C-101 E-2602 2026-07-18~2026-08-17" {
		t.Errorf("the narrowed terms read %q", got)
	}
	nobody := scope.Terms{Span: span}
	if err := nobody.Fit(); err == nil {
		t.Errorf("terms with nobody asking fit")
	} else if got := errs.CodeOf(err); got != errs.CodeNoScope {
		t.Errorf("terms with nobody asking gave %s, want NO_SCOPE", got)
	}
}

func TestOfHandsBackALiveContext(t *testing.T) {
	ctx, cancel, err := scope.Of(context.Background(), "C-101", "E-2601",
		scope.Back(now(), 30), "test", true)
	if err != nil {
		t.Fatalf("building the terms of a query: %v", err)
	}
	defer cancel()
	if err := ctx.Err(); err != nil {
		t.Fatalf("the context handed back is already over: %v", err)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatalf("the context handed back has no deadline")
	}
	if !deadline.After(time.Now()) {
		t.Errorf("the deadline is already past")
	}
	got, err := scope.Read(ctx)
	if err != nil {
		t.Fatalf("reading the terms back: %v", err)
	}
	if got.CountyID != "C-101" || got.EventID != "E-2601" || got.Actor != "test" || !got.Raw {
		t.Errorf("the terms came back as %+v", got)
	}
}

func TestOfRefusals(t *testing.T) {
	_, _, err := scope.Of(context.Background(), "", "", scope.Back(now(), 30), "", true)
	if err == nil {
		t.Fatalf("terms with nobody asking were allowed")
	}
	if got := errs.CodeOf(err); got != errs.CodeNoScope {
		t.Errorf("terms with nobody asking gave %s, want NO_SCOPE", got)
	}
	_, _, err = scope.Of(context.Background(), "", "", scope.Span{}, "test", true)
	if err == nil {
		t.Fatalf("terms with no span were allowed")
	}
}

func TestReadRefusals(t *testing.T) {
	if _, err := scope.Read(nil); err == nil {
		t.Errorf("reading terms off nothing was allowed")
	}
	if _, err := scope.Read(context.Background()); err == nil {
		t.Errorf("reading terms off a bare context was allowed")
	} else if got := errs.CodeOf(err); got != errs.CodeNoScope {
		t.Errorf("a bare context gave %s, want NO_SCOPE", got)
	}
	ctx, cancel, err := scope.Of(context.Background(), "", "",
		scope.Back(now(), 30), "test", true)
	if err != nil {
		t.Fatalf("building the terms of a query: %v", err)
	}
	cancel()
	if _, err := scope.Read(ctx); err == nil {
		t.Errorf("reading terms off a context that is over was allowed")
	} else if got := errs.CodeOf(err); got != errs.CodeNoScope {
		t.Errorf("a context that is over gave %s, want NO_SCOPE", got)
	}
}

func TestNarrowAndWith(t *testing.T) {
	ctx, cancel, err := scope.Of(context.Background(), "", "",
		scope.Back(now(), 30), "test", true)
	if err != nil {
		t.Fatalf("building the terms of a query: %v", err)
	}
	defer cancel()

	shorter, err := scope.Narrow(ctx, scope.Back(now(), 7))
	if err != nil {
		t.Fatalf("narrowing the span: %v", err)
	}
	got, err := scope.Read(shorter)
	if err != nil {
		t.Fatalf("reading the narrowed terms: %v", err)
	}
	if got.Span.Days() != 7 {
		t.Errorf("the narrowed span covers %d day(s), want 7", got.Span.Days())
	}

	county, err := scope.WithCounty(ctx, "C-201")
	if err != nil {
		t.Fatalf("putting a county on the terms: %v", err)
	}
	if got, _ := scope.Read(county); got.CountyID != "C-201" {
		t.Errorf("the county on the terms is %q, want C-201", got.CountyID)
	}

	event, err := scope.WithEvent(ctx, "E-2605")
	if err != nil {
		t.Fatalf("putting an event on the terms: %v", err)
	}
	if got, _ := scope.Read(event); got.EventID != "E-2605" {
		t.Errorf("the event on the terms is %q, want E-2605", got.EventID)
	}

	// The original terms are untouched.
	if got, _ := scope.Read(ctx); got.CountyID != "" || got.EventID != "" {
		t.Errorf("the original terms changed to %+v", got)
	}
}

func TestWithNeedsNoDeadline(t *testing.T) {
	terms := scope.Terms{Span: scope.Back(now(), 30), Actor: "test"}
	ctx, err := scope.With(context.Background(), terms)
	if err != nil {
		t.Fatalf("putting terms on a context: %v", err)
	}
	if _, ok := ctx.Deadline(); ok {
		t.Errorf("a context built without a deadline has one")
	}
	if _, err := scope.Read(ctx); err != nil {
		t.Errorf("reading terms off it: %v", err)
	}
	if _, err := scope.With(context.Background(), scope.Terms{}); err == nil {
		t.Errorf("putting terms that do not fit on a context was allowed")
	}
}

func TestCancelOfTheParentStops(t *testing.T) {
	parent, stop := context.WithCancel(context.Background())
	ctx, cancel, err := scope.Of(parent, "", "", scope.Back(now(), 30), "test", true)
	if err != nil {
		t.Fatalf("building the terms of a query: %v", err)
	}
	defer cancel()
	if _, err := scope.Read(ctx); err != nil {
		t.Fatalf("reading the terms before the parent was stopped: %v", err)
	}
	stop()
	if _, err := scope.Read(ctx); err == nil {
		t.Errorf("reading the terms after the parent was stopped was allowed")
	}
}
