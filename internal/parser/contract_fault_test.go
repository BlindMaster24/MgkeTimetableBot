package parser

// Contract fixtures + fault injection for the college site boundary.
//
// The fixtures in testdata/contract/ pin the HTML shape the parser is
// written against (entry/content wrapper, "Группа - N" heading, dated
// colspan header, discipline/room column pair). They are files, not Go
// string constants, so a site redesign can be captured by dropping the new
// page in and watching this test name what broke.
//
// The fault cases pin the other half of the contract: whatever the site
// does — 500, a body cut mid-stream, a connection dropped, a slow answer
// the caller cancels — the previously cached timetable survives and the
// failure is reported, never silently applied.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/blindmaster24/MgkeTimetableBot/internal/logger"
)

func contractFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "contract", name))
	if err != nil {
		t.Fatalf("contract fixture %s: %v", name, err)
	}
	return data
}

func TestContractFixturesParseThroughFetcher(t *testing.T) {
	groups := contractFixture(t, "groups.html")
	teachers := contractFixture(t, "teachers.html")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/teachers" {
			_, _ = w.Write(teachers)
			return
		}
		_, _ = w.Write(groups)
	}))
	defer srv.Close()

	c := newTestCache(t)
	fetcher := NewFetcher(logger.New("error", nil), c, Options{})
	if err := fetcher.Timetable(t.Context(), srv.URL+"/groups", srv.URL+"/teachers"); err != nil {
		t.Fatalf("timetable from contract fixtures: %v", err)
	}

	for _, group := range []string{"63ТП", "64ТП"} {
		if _, ok := c.GetGroups()[group]; !ok {
			t.Errorf("contract groups fixture: group %s missing from cache (%v)", group, c.GetGroups())
		}
	}
	if _, ok := c.GetTeachers()["Иванов И.И."]; !ok {
		t.Errorf("contract teachers fixture: teacher missing from cache (%v)", c.GetTeachers())
	}
	for _, source := range []string{SourceGroups, SourceTeachers} {
		report, ok := fetcher.Reports()[source]
		if !ok {
			t.Fatalf("no %s report", source)
		}
		if report.KeptOld || !report.OK() {
			t.Errorf("%s contract fixture must parse clean, got %s", source, report.Summary())
		}
	}
}

// faultServer builds one broken-site behaviour per case. Every handler
// answers both the group and the teacher URL the same broken way.
func faultServer(t *testing.T, mode string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "status500":
			http.Error(w, "site exploded", http.StatusInternalServerError)
		case "status503retryafter":
			w.Header().Set("Retry-After", "120")
			http.Error(w, "maintenance", http.StatusServiceUnavailable)
		case "truncated":
			// Promise a full page, deliver a fragment, close: the client
			// must see a broken body, not a short-but-valid timetable.
			body := contractFixture(t, "groups.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Length", "100000")
			_, _ = w.Write(body[:len(body)/3])
		case "dropped":
			hijacker, ok := w.(http.Hijacker)
			if !ok {
				http.Error(w, "no hijack", http.StatusInternalServerError)
				return
			}
			conn, _, err := hijacker.Hijack()
			if err == nil {
				_ = conn.Close()
			}
		case "json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"error":"not a timetable"}`))
		case "slow":
			select {
			case <-r.Context().Done():
			case <-time.After(30 * time.Second):
			}
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetcherFaultInjectionKeepsCache(t *testing.T) {
	for _, mode := range []string{"status500", "status503retryafter", "truncated", "dropped", "json"} {
		t.Run(mode, func(t *testing.T) {
			srv := faultServer(t, mode)
			c := newTestCache(t)
			seedGroups(t, c, 3)

			fetcher := NewFetcher(logger.New("error", nil), c, Options{})
			err := fetcher.Timetable(t.Context(), srv.URL, srv.URL)

			if len(c.GetGroups()) != 3 {
				t.Errorf("fault %s overwrote the cache: %d groups", mode, len(c.GetGroups()))
			}
			report, ok := fetcher.Reports()[SourceGroups]
			if !ok {
				t.Fatal("expected a groups report even on failure")
			}
			if report.OK() {
				t.Errorf("fault %s produced a clean report: %s", mode, report.Summary())
			}
			// A transport/HTTP failure is an error; a 200 with the wrong
			// payload parses to nothing and is kept-old instead. Either
			// way the failure must be visible somewhere.
			if err == nil && !report.KeptOld {
				t.Errorf("fault %s: no error and cache not flagged kept-old", mode)
			}
		})
	}
}

func TestFetcherSlowSiteHonoursContextCancel(t *testing.T) {
	srv := faultServer(t, "slow")
	c := newTestCache(t)
	seedGroups(t, c, 3)

	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	fetcher := NewFetcher(logger.New("error", nil), c, Options{})
	start := time.Now()
	err := fetcher.Timetable(ctx, srv.URL, srv.URL)
	if err == nil {
		t.Fatal("a cancelled slow fetch must error")
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("cancel took %v; the fetch ignored the context", elapsed)
	}
	if len(c.GetGroups()) != 3 {
		t.Errorf("cancelled fetch overwrote the cache: %d groups", len(c.GetGroups()))
	}
}
