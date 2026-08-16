package errs_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"zaiqing/internal/errs"
)

func TestCodesAndStatuses(t *testing.T) {
	cases := []struct {
		code   errs.Code
		status int
		exit   int
	}{
		{errs.CodeBadRequest, 400, 2},
		{errs.CodeNotFound, 404, 3},
		{errs.CodeNoScope, 403, 4},
		{errs.CodeStale, 409, 5},
		{errs.CodeNoRows, 409, 6},
		{errs.CodeConflict, 409, 7},
		{errs.CodeInternal, 500, 1},
	}
	for _, one := range cases {
		err := errs.New(one.code, "something about %s", one.code)
		if got := errs.CodeOf(err); got != one.code {
			t.Errorf("a %s failure reads as %s", one.code, got)
		}
		if got := errs.StatusOf(err); got != one.status {
			t.Errorf("a %s failure answers with %d, want %d", one.code, got, one.status)
		}
		if got := errs.ExitOf(err); got != one.exit {
			t.Errorf("a %s failure leaves with %d, want %d", one.code, got, one.exit)
		}
	}
	if got := errs.StatusOf(nil); got != 200 {
		t.Errorf("no failure answers with %d, want 200", got)
	}
	if got := errs.ExitOf(nil); got != 0 {
		t.Errorf("no failure leaves with %d, want 0", got)
	}
}

func TestMessageCarriesTheCause(t *testing.T) {
	under := errors.New("the disk said no")
	err := errs.Wrap(under, errs.CodeInternal, "writing %s", "the roll")
	want := "INTERNAL: writing the roll: the disk said no"
	if err.Error() != want {
		t.Errorf("the failure reads %q, want %q", err.Error(), want)
	}
	plain := errs.New(errs.CodeNotFound, "county %s", "C-404")
	if plain.Error() != "NOT_FOUND: county C-404" {
		t.Errorf("the failure reads %q", plain.Error())
	}
}

func TestChainIsWalkable(t *testing.T) {
	bottom := errors.New("the disk said no")
	middle := errs.Wrap(bottom, errs.CodeInternal, "writing a file")
	top := errs.Wrap(middle, errs.CodeConflict, "saving the roll")

	if n := errs.Depth(top); n != 3 {
		t.Errorf("the chain holds %d failure(s), want 3", n)
	}
	if got := errs.Deepest(top); got != bottom {
		t.Errorf("the bottom of the chain is %v, want the disk", got)
	}
	if !errors.Is(top, bottom) {
		t.Errorf("the chain does not reach the disk")
	}
	if !errors.Is(top, errs.ErrConflict) {
		t.Errorf("the chain is not recognised as a CONFLICT")
	}
	if !errors.Is(top, errs.ErrInternal) {
		t.Errorf("the chain does not reach the INTERNAL underneath")
	}
	var fault *errs.Fault
	if !errors.As(top, &fault) || fault.Code != errs.CodeConflict {
		t.Errorf("the chain does not hand over a CONFLICT fault: %v", fault)
	}
}

func TestChainOverManyWraps(t *testing.T) {
	err := errors.New("the bottom")
	for i := 0; i < 12; i++ {
		err = errs.Wrap(err, errs.CodeInternal, "layer %d", i)
	}
	if n := errs.Depth(err); n != 13 {
		t.Errorf("the chain holds %d failure(s), want 13", n)
	}
	if got := errs.Deepest(err).Error(); got != "the bottom" {
		t.Errorf("the bottom of the chain is %q", got)
	}
}

func TestAsAndSameKind(t *testing.T) {
	err := errs.New(errs.CodeStale, "too late")
	fault, ok := errs.As(err)
	if !ok || fault.Code != errs.CodeStale {
		t.Errorf("taking the fault out gave %v (found %v)", fault, ok)
	}
	if _, ok := errs.As(errors.New("from somewhere else")); ok {
		t.Errorf("a failure from somewhere else handed over a fault of ours")
	}
	if !errs.SameKind(err, errs.New(errs.CodeStale, "also too late")) {
		t.Errorf("two STALE failures are not the same kind")
	}
	if errs.SameKind(err, errs.New(errs.CodeConflict, "a clash")) {
		t.Errorf("a STALE and a CONFLICT are the same kind")
	}
	if !errs.SameKind(nil, nil) {
		t.Errorf("two absent failures are not the same kind")
	}
	if errs.SameKind(err, nil) {
		t.Errorf("a failure and nothing are the same kind")
	}
}

func TestCodeOfAPlainError(t *testing.T) {
	if got := errs.CodeOf(errors.New("from somewhere else")); got != errs.CodeInternal {
		t.Errorf("a plain failure reads as %s, want INTERNAL", got)
	}
	if got := errs.CodeOf(nil); got != "" {
		t.Errorf("no failure reads as %q, want the empty code", got)
	}
	if got := errs.CodeOf(fmt.Errorf("wrapped: %w", errs.ErrNotFound)); got != errs.CodeNotFound {
		t.Errorf("a wrapped sentinel reads as %s, want NOT_FOUND", got)
	}
}

func TestWrapOfNothing(t *testing.T) {
	err := errs.Wrap(nil, errs.CodeNoRows, "nothing to add up")
	if err == nil {
		t.Fatalf("wrapping nothing gave nothing")
	}
	if got := errs.CodeOf(err); got != errs.CodeNoRows {
		t.Errorf("wrapping nothing gave %s, want NO_ROWS", got)
	}
	if errors.Unwrap(err) != nil {
		t.Errorf("wrapping nothing left something underneath")
	}
	if strings.Contains(err.Error(), "%!w") {
		t.Errorf("wrapping nothing reads %q", err.Error())
	}
}

func TestTallyAndKinds(t *testing.T) {
	rows := []error{
		errs.New(errs.CodeStale, "a"),
		errs.New(errs.CodeStale, "b"),
		errs.New(errs.CodeStale, "c"),
		errs.New(errs.CodeConflict, "d"),
		errs.New(errs.CodeConflict, "e"),
		errs.New(errs.CodeNotFound, "f"),
		nil,
	}
	tally := errs.Tally(rows)
	if len(tally) != 3 {
		t.Fatalf("the tally holds %d row(s), want 3: %v", len(tally), tally)
	}
	if tally[0].Code != errs.CodeStale || tally[0].N != 3 {
		t.Errorf("the busiest code is %s %d, want STALE 3", tally[0].Code, tally[0].N)
	}
	if tally[1].Code != errs.CodeConflict || tally[1].N != 2 {
		t.Errorf("the second code is %s %d, want CONFLICT 2", tally[1].Code, tally[1].N)
	}
	if tally[2].Code != errs.CodeNotFound || tally[2].N != 1 {
		t.Errorf("the third code is %s %d, want NOT_FOUND 1", tally[2].Code, tally[2].N)
	}
	if got := errs.Kinds(rows); got != 3 {
		t.Errorf("the run covers %d kind(s), want 3", got)
	}
	if got := errs.Kinds(nil); got != 0 {
		t.Errorf("an empty run covers %d kind(s), want 0", got)
	}
}

func TestGatherKeepsTheFirstTellingCode(t *testing.T) {
	if got := errs.Gather(errs.CodeInternal, "nothing", nil); got != nil {
		t.Errorf("folding nothing gave %v", got)
	}
	err := errs.Gather(errs.CodeInternal, "looking the reports over", []error{
		errors.New("from somewhere else"),
		errs.New(errs.CodeNoRows, "a"),
		errs.New(errs.CodeBadRequest, "b"),
	})
	if got := errs.CodeOf(err); got != errs.CodeNoRows {
		t.Errorf("the folded failure reads as %s, want NO_ROWS", got)
	}
	all := errs.Gather(errs.CodeConflict, "every one from elsewhere", []error{
		errors.New("one"), errors.New("two"),
	})
	if got := errs.CodeOf(all); got != errs.CodeConflict {
		t.Errorf("folding failures from elsewhere gave %s, want the caller's CONFLICT", got)
	}
	if !strings.Contains(err.Error(), "3 failure(s)") {
		t.Errorf("the folded failure reads %q", err.Error())
	}
	if errors.Unwrap(err) == nil {
		t.Errorf("the folded failure carries nothing underneath it")
	}
}

func TestFaultIsMatchesByCode(t *testing.T) {
	a := errs.New(errs.CodeConflict, "one")
	b := errs.New(errs.CodeConflict, "two")
	c := errs.New(errs.CodeStale, "three")
	if !errors.Is(a, b) {
		t.Errorf("two CONFLICT failures are not matched")
	}
	if errors.Is(a, c) {
		t.Errorf("a CONFLICT matched a STALE")
	}
	var nilFault *errs.Fault
	if nilFault.Error() != "<no fault>" {
		t.Errorf("an absent fault reads %q", nilFault.Error())
	}
	if nilFault.Unwrap() != nil {
		t.Errorf("an absent fault carries something underneath it")
	}
	if nilFault.Is(errs.ErrConflict) {
		t.Errorf("an absent fault matched a sentinel")
	}
}
