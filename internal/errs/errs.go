// Package errs is the one shape every failure in the ledger takes.
//
// A failure carries a category, a sentence about what happened and, when it came
// up out of something else, the failure underneath it. The category decides both
// the HTTP status the service answers with and the status the command line leaves
// with, so it has to survive being handed upwards: every constructor gives back a
// *Fault, and Unwrap and Is are defined on that pointer, which keeps errors.Is,
// errors.As and errors.Unwrap working all the way down a chain.
package errs

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
)

// Code says which category a failure belongs to.
type Code string

// The categories the ledger knows about.
const (
	CodeBadRequest Code = "BAD_REQUEST"
	CodeNotFound   Code = "NOT_FOUND"
	CodeNoScope    Code = "NO_SCOPE"
	CodeStale      Code = "STALE"
	CodeNoRows     Code = "NO_ROWS"
	CodeConflict   Code = "CONFLICT"
	CodeInternal   Code = "INTERNAL"
)

// One sentinel per category, so a caller can ask errors.Is about a category
// without building a failure of its own.
var (
	ErrBadRequest = errors.New("BAD_REQUEST")
	ErrNotFound   = errors.New("NOT_FOUND")
	ErrNoScope    = errors.New("NO_SCOPE")
	ErrStale      = errors.New("STALE")
	ErrNoRows     = errors.New("NO_ROWS")
	ErrConflict   = errors.New("CONFLICT")
	ErrInternal   = errors.New("INTERNAL")
)

var sentinels = map[Code]error{
	CodeBadRequest: ErrBadRequest,
	CodeNotFound:   ErrNotFound,
	CodeNoScope:    ErrNoScope,
	CodeStale:      ErrStale,
	CodeNoRows:     ErrNoRows,
	CodeConflict:   ErrConflict,
	CodeInternal:   ErrInternal,
}

var statuses = map[Code]int{
	CodeBadRequest: http.StatusBadRequest,
	CodeNotFound:   http.StatusNotFound,
	CodeNoScope:    http.StatusForbidden,
	CodeStale:      http.StatusConflict,
	CodeNoRows:     http.StatusConflict,
	CodeConflict:   http.StatusConflict,
	CodeInternal:   http.StatusInternalServerError,
}

var exits = map[Code]int{
	CodeBadRequest: 2,
	CodeNotFound:   3,
	CodeNoScope:    4,
	CodeStale:      5,
	CodeNoRows:     6,
	CodeConflict:   7,
	CodeInternal:   1,
}

// Fault is one failure.
type Fault struct {
	// Code is the category the failure belongs to.
	Code Code `json:"code"`
	// What is the sentence about what happened.
	What string `json:"what"`
	// Cause is the failure underneath, absent when there is none.
	Cause error `json:"-"`
}

// New builds a failure with nothing underneath it.
func New(code Code, format string, args ...any) *Fault {
	return &Fault{Code: code, What: fmt.Sprintf(format, args...)}
}

// Wrap builds a failure that carries the one underneath it.
//
// Wrapping nothing is allowed and gives back a failure with nothing underneath,
// so a caller does not have to check first.
func Wrap(cause error, code Code, format string, args ...any) *Fault {
	return &Fault{Code: code, What: fmt.Sprintf(format, args...), Cause: cause}
}

// Error prints the category, the sentence and the failure underneath.
func (f *Fault) Error() string {
	if f == nil {
		return "<no fault>"
	}
	if f.Cause == nil {
		return string(f.Code) + ": " + f.What
	}
	return string(f.Code) + ": " + f.What + ": " + f.Cause.Error()
}

// Unwrap hands back the failure underneath, so a chain can be walked.
func (f *Fault) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.Cause
}

// Is answers whether this failure counts as the target.
//
// The sentinel for the same category counts, and so does any other fault
// carrying the same category.
func (f *Fault) Is(target error) bool {
	if f == nil || target == nil {
		return false
	}
	if want, ok := sentinels[f.Code]; ok && want == target {
		return true
	}
	var other *Fault
	if errors.As(target, &other) && other != nil {
		return other.Code == f.Code
	}
	return false
}

// As pulls one of our faults out of a failure.
func As(err error) (*Fault, bool) {
	var f *Fault
	if errors.As(err, &f) && f != nil {
		return f, true
	}
	return nil, false
}

// CodeOf reads the category off a failure.
//
// A failure that is not one of ours and does not carry one of our sentinels reads
// as INTERNAL; no failure at all reads as the empty category.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	if f, ok := As(err); ok {
		return f.Code
	}
	for code, sentinel := range sentinels {
		if errors.Is(err, sentinel) {
			return code
		}
	}
	return CodeInternal
}

// StatusOf reads the HTTP status a failure should answer with.
func StatusOf(err error) int {
	if err == nil {
		return http.StatusOK
	}
	if status, ok := statuses[CodeOf(err)]; ok {
		return status
	}
	return http.StatusInternalServerError
}

// ExitOf reads the status the command line should leave with.
func ExitOf(err error) int {
	if err == nil {
		return 0
	}
	if exit, ok := exits[CodeOf(err)]; ok {
		return exit
	}
	return 1
}

// SameKind reports whether two failures belong to the same category.
func SameKind(a, b error) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return CodeOf(a) == CodeOf(b)
}

// Deepest walks to the bottom of a chain.
func Deepest(err error) error {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
	}
}

// Depth counts how many failures a chain holds.
func Depth(err error) int {
	n := 0
	for err != nil {
		n++
		err = errors.Unwrap(err)
	}
	return n
}

// Count is how many failures of one category a run turned up.
type Count struct {
	Code Code `json:"code"`
	N    int  `json:"n"`
}

// Tally counts a run of failures by category, busiest first.
//
// Categories with the same count come out in the category's own order, so the
// tally is the same on every run.
func Tally(rows []error) []Count {
	seen := map[Code]int{}
	for _, one := range rows {
		if one == nil {
			continue
		}
		seen[CodeOf(one)]++
	}
	out := make([]Count, 0, len(seen))
	for code, n := range seen {
		out = append(out, Count{Code: code, N: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].Code < out[j].Code
	})
	return out
}

// Kinds counts how many categories a run of failures covers.
func Kinds(rows []error) int {
	return len(Tally(rows))
}

// Gather folds a run of failures into one.
//
// The category is the first one of ours found in the run, so folding does not
// throw away what the run was actually about; when nothing in the run is one of
// ours the caller's category stands. Folding an empty run gives nothing.
func Gather(code Code, what string, rows []error) error {
	live := make([]error, 0, len(rows))
	for _, one := range rows {
		if one != nil {
			live = append(live, one)
		}
	}
	if len(live) == 0 {
		return nil
	}
	pick := code
	for _, one := range live {
		if f, ok := As(one); ok {
			pick = f.Code
			break
		}
	}
	return Wrap(live[0], pick, "%s (%d failure(s))", what, len(live))
}
