// Package trace keeps count of the work the ledger has in flight.
//
// A piece of work is begun and then finished, and both halves belong together:
// Start marks the beginning and hands back the closure that marks the end, so the
// only correct way to use it is to call what it hands back. Written as a deferred
// call that means deferring the closure, not deferring Start - deferring Start
// itself would leave the closure it returns unused, so nothing would ever be
// marked finished and the count of work in flight could only climb.
//
// Time here is counted in ticks rather than read off a clock, so a board's numbers
// are the same on every run and on every machine.
package trace

import (
	"sort"
	"sync"

	"zaiqing/internal/errs"
)

// Limit is how many pieces of work may be in flight at once by default.
const Limit = 8

// Span is one piece of work the board watched.
type Span struct {
	// What the work was.
	What string `json:"what"`
	// Order is where this span came in the run, counting from one.
	Order int `json:"order"`
	// Begun is the tick the work began on.
	Begun int64 `json:"begun"`
	// Ended is the tick the work finished on, zero while it is still in flight.
	Ended int64 `json:"ended"`
}

// Done says whether the span was ever marked finished.
func (s Span) Done() bool {
	return s.Ended > 0
}

// Ticks is how many ticks the work took, zero while it is still in flight.
func (s Span) Ticks() int64 {
	if !s.Done() {
		return 0
	}
	return s.Ended - s.Begun
}

// Board counts the work in flight and remembers what it watched.
type Board struct {
	mu    sync.Mutex
	tick  int64
	live  int
	peak  int
	done  int
	begun int
	limit int
	spans []*Span
}

// New builds a board.
func New() *Board {
	return &Board{limit: Limit}
}

// NewWithLimit builds a board that allows a different amount of work in flight.
func NewWithLimit(limit int) *Board {
	if limit < 1 {
		limit = 1
	}
	return &Board{limit: limit}
}

// next hands back the next tick, the lock already being held.
func (b *Board) next() int64 {
	b.tick++
	return b.tick
}

// Start marks one piece of work as begun and hands back what marks it finished.
//
// The closure handed back is the other half of this call: whoever begins the work
// has to call it when the work is over. Calling it twice is harmless; never
// calling it leaves the work in flight for good.
func (b *Board) Start(what string) func() {
	b.mu.Lock()
	b.begun++
	b.live++
	if b.live > b.peak {
		b.peak = b.live
	}
	span := &Span{What: what, Order: b.begun, Begun: b.next()}
	b.spans = append(b.spans, span)
	b.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.live--
			b.done++
			span.Ended = b.next()
		})
	}
}

// Run runs one piece of work with the board watching.
//
// The closure Start hands back is what gets deferred, so the work is marked
// finished however the work returns.
func (b *Board) Run(what string, work func() error) error {
	if err := b.room(what); err != nil {
		return err
	}
	defer b.Start(what)()
	return work()
}

// room reports whether there is room for one more piece of work.
func (b *Board) room(what string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.live >= b.limit {
		return errs.New(errs.CodeConflict,
			"%d piece(s) of work already in flight, no room for %q", b.live, what)
	}
	return nil
}

// Live is how much work is in flight now.
func (b *Board) Live() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.live
}

// Done is how much work has been marked finished.
func (b *Board) Done() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.done
}

// Begun is how much work has been marked begun.
func (b *Board) Begun() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.begun
}

// Peak is the most work that was ever in flight at once.
func (b *Board) Peak() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.peak
}

// Limit is how much work may be in flight at once.
func (b *Board) Limit() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.limit
}

// Idle says whether nothing is in flight.
func (b *Board) Idle() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.live == 0
}

// Balanced says whether everything that began has been marked finished.
func (b *Board) Balanced() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.begun == b.done && b.live == 0
}

// Spans lists what the board watched, in the order the work began.
func (b *Board) Spans() []Span {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Span, 0, len(b.spans))
	for _, one := range b.spans {
		out = append(out, *one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

// Open lists the spans that were never marked finished, in the order they began.
func (b *Board) Open() []Span {
	out := make([]Span, 0)
	for _, one := range b.Spans() {
		if one.Done() {
			continue
		}
		out = append(out, one)
	}
	return out
}

// Finished lists the spans that were marked finished, longest first and then in
// the order they began.
func (b *Board) Finished() []Span {
	out := make([]Span, 0)
	for _, one := range b.Spans() {
		if !one.Done() {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Ticks() != out[j].Ticks() {
			return out[i].Ticks() > out[j].Ticks()
		}
		return out[i].Order < out[j].Order
	})
	return out
}

// Longest is the piece of work that took the most ticks, and whether there was
// one.
func (b *Board) Longest() (Span, bool) {
	rows := b.Finished()
	if len(rows) == 0 {
		return Span{}, false
	}
	return rows[0], true
}

// Reset empties the board.
func (b *Board) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.tick = 0
	b.live = 0
	b.peak = 0
	b.done = 0
	b.begun = 0
	b.spans = nil
}
