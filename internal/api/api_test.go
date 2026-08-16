package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zaiqing/internal/api"
	"zaiqing/internal/report"
	"zaiqing/internal/seed"
	"zaiqing/internal/shelter"
	"zaiqing/internal/survey"
)

// server builds a server over the demonstration ledger.
func server(t *testing.T) *api.Server {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("build the demonstration ledger: %v", err)
	}
	return api.New(api.Deps{
		Store:   st,
		Report:  report.New(st),
		Survey:  survey.New(st),
		Shelter: shelter.New(st),
	})
}

// promptly is how long one request may take to answer. Everything the ledger reads
// is in memory, so a request that has not answered in this long is not slow, it is
// stuck.
const promptly = 3 * time.Second

// call makes one request, with the actor header set unless it is asked to be left
// off, and hands back the recorder.
//
// Some routes work every county out at once, so a route that never answers would
// hang the whole run instead of saying so. Waiting with a limit turns that into one
// plain failure on the test that asked.
func call(t *testing.T, s *api.Server, method, path string, actor bool) *httptest.ResponseRecorder {
	t.Helper()
	head := map[string]string{}
	if actor {
		head["X-Actor"] = "test"
	}
	return callWith(t, s, method, path, head)
}

// callWith makes one request with the headers given. Every request in this file
// goes through here, so nothing can slip past the limit.
func callWith(t *testing.T, s *api.Server, method, path string,
	head map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	for name, value := range head {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.ServeHTTP(rec, req)
	}()
	select {
	case <-done:
		return rec
	case <-time.After(promptly):
		t.Fatalf("%s %s did not answer within %s: the request is stuck, not slow",
			method, path, promptly)
		return rec
	}
}

// body reads a JSON body into a map.
func body(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	out := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("read the body as an object: %v\n%s", err, rec.Body.String())
	}
	return out
}

// num reads a number off a JSON body.
func num(t *testing.T, in map[string]any, key string) float64 {
	t.Helper()
	got, ok := in[key]
	if !ok {
		t.Fatalf("the body has no %q: %v", key, in)
	}
	out, ok := got.(float64)
	if !ok {
		t.Fatalf("%q is %T, not a number", key, got)
	}
	return out
}

func TestHealthz(t *testing.T) {
	rec := call(t, server(t), http.MethodGet, "/healthz", false)
	if rec.Code != http.StatusOK {
		t.Errorf("/healthz answered %d, want 200", rec.Code)
	}
}

func TestLedgerRoutesNeedNoHeader(t *testing.T) {
	s := server(t)
	for _, path := range []string{
		"/api/counties", "/api/events", "/api/shelters", "/api/supplies", "/api/moves",
	} {
		rec := call(t, s, http.MethodGet, path, false)
		if rec.Code != http.StatusOK {
			t.Errorf("%s answered %d without aactor header, want 200", path, rec.Code)
		}
	}
}

func TestReportRoutesNeedTheActorHeader(t *testing.T) {
	s := server(t)
	paths := []string{
		"/api/reports", "/api/warnings", "/api/report/overview", "/api/report/events",
		"/api/report/counties", "/api/report/hazards", "/api/report/warnings",
		"/api/report/shelters", "/api/report/gaps", "/api/report/surveys",
		"/api/report/sweep", "/api/report/audit", "/api/report/roll",
		"/api/counties/C-101/card", "/api/events/E-2601/fold",
	}
	for _, path := range paths {
		if rec := call(t, s, http.MethodGet, path, false); rec.Code != http.StatusForbidden {
			t.Errorf("%s answered %d with noactor header, want 403", path, rec.Code)
		}
		if rec := call(t, s, http.MethodGet, path, true); rec.Code != http.StatusOK {
			t.Errorf("%s answered %d, want 200:\n%s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestOverviewRoute(t *testing.T) {
	rec := call(t, server(t), http.MethodGet, "/api/report/overview", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("the overview answered %d:\n%s", rec.Code, rec.Body.String())
	}
	out := body(t, rec)
	cases := map[string]float64{
		"counties":      14,
		"events":        7,
		"open_events":   5,
		"reports":       19,
		"reporting":     12,
		"quiet":         2,
		"affected":      269700,
		"moved":         61050,
		"toll":          29,
		"houses_down":   1505,
		"loss_yuan":     479240000,
		"warnings":      13,
		"live_warnings": 5,
		"beds":          38300,
		"staying":       32990,
		"checked":       4,
		"refusals":      1,
		"short":         9,
	}
	for key, want := range cases {
		if got := num(t, out, key); got != want {
			t.Errorf("the overview reads %s=%v, want %v", key, got, want)
		}
	}
	if got := out["worst_level"]; got != "红色" {
		t.Errorf("the overview reads worst_level=%v, want 红色", got)
	}
}

func TestCountyHeaderNarrowsTheQuery(t *testing.T) {
	s := server(t)
	rec := callWith(t, s, http.MethodGet, "/api/report/overview",
		map[string]string{"X-Actor": "test", "X-County": "C-101"})
	if rec.Code != http.StatusOK {
		t.Fatalf("the overview of one county answered %d:\n%s", rec.Code, rec.Body.String())
	}
	out := body(t, rec)
	if got := num(t, out, "reports"); got != 2 {
		t.Errorf("C-101 filed %v report(s), want 2", got)
	}
	if got := num(t, out, "loss_yuan"); got != 81740000 {
		t.Errorf("C-101 lost %v yuan, want 81740000", got)
	}
}

func TestEventHeaderNarrowsTheQuery(t *testing.T) {
	s := server(t)
	rec := callWith(t, s, http.MethodGet, "/api/report/overview",
		map[string]string{"X-Actor": "test", "X-Event": "E-2601"})
	if rec.Code != http.StatusOK {
		t.Fatalf("the overview of one event answered %d:\n%s", rec.Code, rec.Body.String())
	}
	out := body(t, rec)
	if got := num(t, out, "reports"); got != 5 {
		t.Errorf("E-2601 has %v report(s), want 5", got)
	}
	if got := num(t, out, "loss_yuan"); got != 134790000 {
		t.Errorf("E-2601 lost %v yuan, want 134790000", got)
	}
}

func TestDaysQueryChangesTheStretch(t *testing.T) {
	s := server(t)
	short := body(t, call(t, s, http.MethodGet, "/api/report/overview?days=3", true))
	long := body(t, call(t, s, http.MethodGet, "/api/report/overview?days=60", true))
	if num(t, short, "reports") >= num(t, long, "reports") {
		t.Errorf("three days holds %v report(s) and sixty holds %v",
			num(t, short, "reports"), num(t, long, "reports"))
	}
	if got := num(t, long, "reports"); got != 19 {
		t.Errorf("sixty days holds %v report(s), want 19", got)
	}
}

func TestNotFoundRoutes(t *testing.T) {
	s := server(t)
	cases := []struct {
		path   string
		actor  bool
		status int
	}{
		{"/api/counties/C-999", false, http.StatusNotFound},
		{"/api/events/E-9999", false, http.StatusNotFound},
		{"/api/reports/R-9999", false, http.StatusNotFound},
		{"/api/shelters/S-9999", false, http.StatusNotFound},
		{"/api/counties/C-999/card", true, http.StatusNotFound},
		{"/api/events/E-9999/fold", true, http.StatusNotFound},
	}
	for _, one := range cases {
		rec := call(t, s, http.MethodGet, one.path, one.actor)
		if rec.Code != one.status {
			t.Errorf("%s answered %d, want %d", one.path, rec.Code, one.status)
		}
	}
}

func TestFoldRouteReportsWhyItStopped(t *testing.T) {
	rec := call(t, server(t), http.MethodGet, "/api/events/E-2606/fold", true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("folding E-2606 answered %d, want 409:\n%s", rec.Code, rec.Body.String())
	}
	out := body(t, rec)
	if got := out["code"]; got != "CONFLICT" {
		t.Errorf("folding E-2606 reads code=%v, want CONFLICT", got)
	}
}

func TestSurveyRouteTellsCheckedFromClear(t *testing.T) {
	s := server(t)
	// C-103 was checked and something was found.
	hit := body(t, call(t, s, http.MethodGet, "/api/counties/C-103/survey", true))
	if got := hit["state"]; got != "hit" {
		t.Errorf("C-103 reads state=%v, want hit", got)
	}
	if got := hit["survey_id"]; got != "V-0001" {
		t.Errorf("C-103 reads survey_id=%v, want V-0001", got)
	}
	// C-304 was checked and nothing was found: checked, and nothing to read.
	clear := body(t, call(t, s, http.MethodGet, "/api/counties/C-304/survey", true))
	if got := clear["state"]; got != "clear" {
		t.Errorf("C-304 reads state=%v, want clear", got)
	}
	if got := clear["checked"]; got != true {
		t.Errorf("C-304 reads checked=%v, want true", got)
	}
	if got := clear["survey_id"]; got != "" {
		t.Errorf("C-304 reads survey_id=%v, want nothing to read", got)
	}
	// C-403 nobody has been to.
	away := body(t, call(t, s, http.MethodGet, "/api/counties/C-403/survey", true))
	if got := away["state"]; got != "unvisited" {
		t.Errorf("C-403 reads state=%v, want unvisited", got)
	}
	if got := away["checked"]; got != false {
		t.Errorf("C-403 reads checked=%v, want false", got)
	}
}

func TestWorkRouteIsBalanced(t *testing.T) {
	s := server(t)
	if rec := call(t, s, http.MethodGet, "/api/report/sweep", true); rec.Code != http.StatusOK {
		t.Fatalf("the sweep answered %d", rec.Code)
	}
	out := body(t, call(t, s, http.MethodGet, "/api/report/work", true))
	if got := num(t, out, "begun"); got == 0 {
		t.Fatalf("the work board watched nothing")
	}
	if num(t, out, "done") != num(t, out, "begun") {
		t.Errorf("%v piece(s) of work were begun and %v marked finished",
			num(t, out, "begun"), num(t, out, "done"))
	}
	if got := num(t, out, "live"); got != 0 {
		t.Errorf("%v piece(s) of work are still in flight, want none", got)
	}
	if got := out["balanced"]; got != true {
		t.Errorf("the work board reads balanced=%v, want true", got)
	}
}

func TestPlaceMovesPeopleIn(t *testing.T) {
	s := server(t)
	rec := call(t, s, http.MethodPost, "/api/counties/C-101/place?people=300", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("placing 300 people answered %d:\n%s", rec.Code, rec.Body.String())
	}
	after := body(t, call(t, s, http.MethodGet, "/api/shelters/S-0002", false))
	if got := num(t, after, "staying"); got != 4420 {
		t.Errorf("S-0002 now holds %v, want 4420", got)
	}
}

func TestPlaceRefusals(t *testing.T) {
	s := server(t)
	cases := []struct {
		path   string
		status int
	}{
		{"/api/counties/C-101/place", http.StatusBadRequest},
		{"/api/counties/C-101/place?people=0", http.StatusBadRequest},
		{"/api/counties/C-999/place?people=10", http.StatusNotFound},
		{"/api/counties/C-101/place?people=999999", http.StatusConflict},
	}
	for _, one := range cases {
		rec := call(t, s, http.MethodPost, one.path, true)
		if rec.Code != one.status {
			t.Errorf("%s answered %d, want %d:\n%s",
				one.path, rec.Code, one.status, rec.Body.String())
		}
	}
	if rec := call(t, s, http.MethodPost, "/api/counties/C-101/place?people=10", false); rec.Code != http.StatusForbidden {
		t.Errorf("placing people with noactor header answered %d, want 403", rec.Code)
	}
}

func TestMarkCheckedAddsAPlaceWithNothingInIt(t *testing.T) {
	s := server(t)
	before := body(t, call(t, s, http.MethodGet, "/api/counties/C-403/survey", true))
	if got := before["checked"]; got != false {
		t.Fatalf("C-403 already reads checked=%v", got)
	}
	if rec := call(t, s, http.MethodPost, "/api/counties/C-403/checked", true); rec.Code != http.StatusOK {
		t.Fatalf("marking C-403 checked answered %d:\n%s", rec.Code, rec.Body.String())
	}
	after := body(t, call(t, s, http.MethodGet, "/api/counties/C-403/survey", true))
	if got := after["checked"]; got != true {
		t.Errorf("C-403 reads checked=%v after being marked, want true", got)
	}
	if got := after["state"]; got != "clear" {
		t.Errorf("C-403 reads state=%v after being marked, want clear", got)
	}
	if got := after["survey_id"]; got != "" {
		t.Errorf("C-403 reads survey_id=%v after being marked, want nothing to read", got)
	}
	// And the survey board now counts it as checked with nothing found.
	board := body(t, call(t, s, http.MethodGet, "/api/report/surveys", true))
	if got := num(t, board, "checked"); got != 5 {
		t.Errorf("the survey board counts %v checked county(s), want 5", got)
	}
	if got := num(t, board, "clear"); got != 2 {
		t.Errorf("the survey board counts %v clear county(s), want 2", got)
	}
	if got := num(t, board, "hit"); got != 3 {
		t.Errorf("the survey board counts %v county(s) with something found, want 3", got)
	}
}

func TestMarkCheckedRefusals(t *testing.T) {
	s := server(t)
	if rec := call(t, s, http.MethodPost, "/api/counties/C-999/checked", true); rec.Code != http.StatusNotFound {
		t.Errorf("marking a county that is not on the books answered %d, want 404", rec.Code)
	}
	if rec := call(t, s, http.MethodPost, "/api/counties/C-403/checked", false); rec.Code != http.StatusForbidden {
		t.Errorf("marking a county checked with noactor header answered %d, want 403", rec.Code)
	}
}

func TestWrongMethod(t *testing.T) {
	s := server(t)
	rec := call(t, s, http.MethodPost, "/api/counties", true)
	if rec.Code == http.StatusOK {
		t.Errorf("posting to a read-only route answered 200")
	}
}
