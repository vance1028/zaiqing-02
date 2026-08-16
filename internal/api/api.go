// Package api puts the ledger behind HTTP.
//
// The service has no authentication of its own: the X-Actor header only says who
// is asking, for the books, and X-County and X-Event narrow a query. It is meant
// for local and in-container use.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"zaiqing/internal/errs"
	"zaiqing/internal/model"
	"zaiqing/internal/report"
	"zaiqing/internal/scope"
	"zaiqing/internal/shelter"
	"zaiqing/internal/store"
	"zaiqing/internal/survey"
)

// Deps is what the server needs to answer a request.
type Deps struct {
	Store   *store.Store
	Report  *report.Service
	Survey  *survey.Service
	Shelter *shelter.Service
	Now     func() time.Time
}

// Server answers the requests.
type Server struct {
	deps Deps
	mux  *http.ServeMux
}

// New builds a server.
func New(deps Deps) *Server {
	if deps.Now == nil {
		deps.Now = deps.Store.Now
	}
	s := &Server{deps: deps, mux: http.NewServeMux()}
	s.routes()
	return s
}

// ServeHTTP answers one request, turning a panic into a 500.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if caught := recover(); caught != nil {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":   string(errs.CodeInternal),
				"detail": "the ledger could not answer that",
			})
		}
	}()
	s.mux.ServeHTTP(w, r)
}

// routes wires every route up.
func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.healthz)

	s.mux.HandleFunc("GET /api/counties", s.counties)
	s.mux.HandleFunc("GET /api/counties/{id}", s.county)
	s.mux.HandleFunc("GET /api/events", s.events)
	s.mux.HandleFunc("GET /api/events/{id}", s.event)
	s.mux.HandleFunc("GET /api/reports", s.reports)
	s.mux.HandleFunc("GET /api/reports/{id}", s.oneReport)
	s.mux.HandleFunc("GET /api/warnings", s.warnings)
	s.mux.HandleFunc("GET /api/shelters", s.shelters)
	s.mux.HandleFunc("GET /api/shelters/{id}", s.shelterOne)
	s.mux.HandleFunc("GET /api/supplies", s.supplies)
	s.mux.HandleFunc("GET /api/moves", s.moves)

	s.mux.HandleFunc("GET /api/report/overview", s.overview)
	s.mux.HandleFunc("GET /api/report/events", s.reportEvents)
	s.mux.HandleFunc("GET /api/report/counties", s.reportCounties)
	s.mux.HandleFunc("GET /api/report/hazards", s.reportHazards)
	s.mux.HandleFunc("GET /api/report/warnings", s.reportWarnings)
	s.mux.HandleFunc("GET /api/report/shelters", s.reportShelters)
	s.mux.HandleFunc("GET /api/report/gaps", s.reportGaps)
	s.mux.HandleFunc("GET /api/report/surveys", s.reportSurveys)
	s.mux.HandleFunc("GET /api/report/sweep", s.reportSweep)
	s.mux.HandleFunc("GET /api/report/audit", s.reportAudit)
	s.mux.HandleFunc("GET /api/report/roll", s.reportRoll)
	s.mux.HandleFunc("GET /api/report/work", s.reportWork)
	s.mux.HandleFunc("GET /api/counties/{id}/card", s.card)
	s.mux.HandleFunc("GET /api/counties/{id}/survey", s.countySurvey)
	s.mux.HandleFunc("GET /api/events/{id}/fold", s.fold)

	s.mux.HandleFunc("POST /api/counties/{id}/place", s.place)
	s.mux.HandleFunc("POST /api/counties/{id}/checked", s.markChecked)
}

// write answers with a body.
func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeErr answers with a failure.
func writeErr(w http.ResponseWriter, err error) {
	code := errs.CodeOf(err)
	write(w, errs.StatusOf(err), map[string]any{
		"code":   string(code),
		"detail": err.Error(),
	})
}

// healthz answers that the ledger is up.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{
		"ok":  true,
		"now": model.Clock(s.deps.Now()),
	})
}

// terms builds the terms of a query out of a request.
func (s *Server) terms(r *http.Request) (scope.Terms, error) {
	actor := r.Header.Get("X-Actor")
	if actor == "" {
		return scope.Terms{}, errs.New(errs.CodeNoScope, "this call needs an X-Actor header")
	}
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return scope.Terms{}, errs.New(errs.CodeBadRequest, "days=%q", raw)
		}
		days = n
	}
	return scope.Terms{
		CountyID: r.Header.Get("X-County"),
		EventID:  r.Header.Get("X-Event"),
		Span:     scope.Back(s.deps.Now(), days),
		Actor:    actor,
		Raw:      true,
	}, nil
}

// held builds a context carrying the terms of a query, and the call that ends it.
func (s *Server) held(r *http.Request) (context.Context, context.CancelFunc, error) {
	terms, err := s.terms(r)
	if err != nil {
		return nil, nil, err
	}
	return scope.Of(r.Context(), terms.CountyID, terms.EventID,
		terms.Span, terms.Actor, terms.Raw)
}

// counties answers the county list.
func (s *Server) counties(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{"counties": s.deps.Store.ListCounties()})
}

// county answers one county.
func (s *Server) county(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.County(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// events answers the event list.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{"events": s.deps.Store.ListEvents()})
}

// event answers one event.
func (s *Server) event(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Event(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// reports answers the report list.
func (s *Server) reports(w http.ResponseWriter, r *http.Request) {
	terms, err := s.terms(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	rows := s.deps.Store.ListReports(store.ReportFilter{
		EventID:  terms.EventID,
		CountyID: terms.CountyID,
		From:     terms.Span.From,
		To:       terms.Span.To,
	})
	write(w, http.StatusOK, map[string]any{"label": terms.Label(), "reports": rows})
}

// oneReport answers one report.
func (s *Server) oneReport(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Report(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// warnings answers the warning list.
func (s *Server) warnings(w http.ResponseWriter, r *http.Request) {
	terms, err := s.terms(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	rows := s.deps.Store.ListWarnings(store.WarningFilter{
		EventID:  terms.EventID,
		CountyID: terms.CountyID,
		From:     terms.Span.From,
		To:       terms.Span.To,
	})
	write(w, http.StatusOK, map[string]any{"label": terms.Label(), "warnings": rows})
}

// shelters answers the shelter list.
func (s *Server) shelters(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{
		"shelters": s.deps.Store.ListShelters(r.Header.Get("X-County")),
	})
}

// shelterOne answers one shelter.
func (s *Server) shelterOne(w http.ResponseWriter, r *http.Request) {
	one, err := s.deps.Store.Shelter(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, one)
}

// supplies answers the supply list.
func (s *Server) supplies(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{"supplies": s.deps.Store.ListSupplies()})
}

// moves answers the dispatch list.
func (s *Server) moves(w http.ResponseWriter, r *http.Request) {
	write(w, http.StatusOK, map[string]any{
		"moves": s.deps.Store.ListMoves(r.Header.Get("X-County")),
	})
}

// overview answers the whole ledger at a glance.
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Overview(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportEvents answers the event board.
func (s *Server) reportEvents(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Events(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportCounties answers the loss by county.
func (s *Server) reportCounties(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Counties(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportHazards answers the loss by hazard.
func (s *Server) reportHazards(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Hazards(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportWarnings answers the warning book.
func (s *Server) reportWarnings(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Warnings(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportShelters answers the shelter book.
func (s *Server) reportShelters(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Shelters(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportGaps answers the bed shortfall board.
func (s *Server) reportGaps(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Gaps(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"gaps": out})
}

// reportSurveys answers the survey book.
func (s *Server) reportSurveys(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Surveys(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportSweep answers the county-by-county sweep.
func (s *Server) reportSweep(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Sweep(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportAudit answers the board of reports that do not fit.
func (s *Server) reportAudit(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Audit(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportRoll answers one card per county.
func (s *Server) reportRoll(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Roll(ctx)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// reportWork answers what the work board has to say.
func (s *Server) reportWork(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	if _, err := s.deps.Report.Overview(ctx); err != nil {
		writeErr(w, err)
		return
	}
	if _, err := s.deps.Report.Sweep(ctx); err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, s.deps.Report.Work())
}

// card answers one county's card.
func (s *Server) card(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Card(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// countySurvey answers what the survey book says about one county.
func (s *Server) countySurvey(w http.ResponseWriter, r *http.Request) {
	out, err := s.deps.Survey.Line(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// fold answers one event's folded summary.
func (s *Server) fold(w http.ResponseWriter, r *http.Request) {
	ctx, done, err := s.held(r)
	if err != nil {
		writeErr(w, err)
		return
	}
	defer done()
	out, err := s.deps.Report.Fold(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

// place finds room for people in a county.
func (s *Server) place(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Actor") == "" {
		writeErr(w, errs.New(errs.CodeNoScope, "this call needs an X-Actor header"))
		return
	}
	raw := r.URL.Query().Get("people")
	people, err := strconv.Atoi(raw)
	if err != nil {
		writeErr(w, errs.New(errs.CodeBadRequest, "people=%q", raw))
		return
	}
	used, err := s.deps.Shelter.Place(r.PathValue("id"), people)
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"county_id": r.PathValue("id"), "used": used})
}

// markChecked files a county as checked with nothing to report.
func (s *Server) markChecked(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Actor") == "" {
		writeErr(w, errs.New(errs.CodeNoScope, "this call needs an X-Actor header"))
		return
	}
	if err := s.deps.Store.MarkChecked(r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	out, err := s.deps.Survey.Line(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	write(w, http.StatusOK, out)
}
