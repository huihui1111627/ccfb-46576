package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"interestrecon/internal/report"
	"interestrecon/internal/sim"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	ds := sim.Generate(800, 99)
	pf := report.Run(ds)
	srv := NewServer(ds, pf)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, ts
}

func getJSON(t *testing.T, url string, v any) int {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if v != nil && res.StatusCode == 200 {
		if err := json.NewDecoder(res.Body).Decode(v); err != nil {
			t.Fatalf("decode %s: %v", url, err)
		}
	}
	return res.StatusCode
}

func TestAPIRoutes(t *testing.T) {
	_, ts := newTestServer(t)

	var summary summaryDTO
	if code := getJSON(t, ts.URL+"/api/summary", &summary); code != 200 {
		t.Fatalf("summary code %d", code)
	}
	if summary.TotalInstruments != 800 {
		t.Fatalf("summary total %d", summary.TotalInstruments)
	}
	if summary.ControlDiff != 0 {
		t.Fatalf("control diff %d, want 0", summary.ControlDiff)
	}
	if summary.Act365FullStandard.DiffInstruments != 0 {
		t.Fatalf("standardised world diffs %d", summary.Act365FullStandard.DiffInstruments)
	}

	var causes []causeDTO
	if code := getJSON(t, ts.URL+"/api/causes", &causes); code != 200 || len(causes) != 5 {
		t.Fatalf("causes code=%d n=%d", code, len(causes))
	}

	var products []productDTO
	if code := getJSON(t, ts.URL+"/api/products", &products); code != 200 || len(products) != 12 {
		t.Fatalf("products code=%d n=%d", code, len(products))
	}

	var rows []instrumentRowDTO
	if code := getJSON(t, ts.URL+"/api/instruments?diffOnly=1", &rows); code != 200 {
		t.Fatalf("instruments code %d", code)
	}
	if len(rows) == 0 || len(rows) > 500 {
		t.Fatalf("filtered rows %d", len(rows))
	}
	for _, r := range rows {
		if r.Delta == "0.00" && len(r.Causes) == 0 {
			t.Fatalf("diffOnly returned a clean instrument %s", r.ID)
		}
	}

	// Detail + calendar for a real diff instrument.
	id := rows[0].ID
	var detail instrumentDetailDTO
	if code := getJSON(t, ts.URL+"/api/instrument/"+id, &detail); code != 200 {
		t.Fatalf("detail code %d", code)
	}
	if !detail.ReferenceOK {
		t.Fatalf("reference mismatch for %s", id)
	}
	if len(detail.PeriodsA) == 0 || len(detail.Diff.Periods) == 0 {
		t.Fatal("empty periods")
	}

	var cal map[string]any
	if code := getJSON(t, ts.URL+"/api/instrument/"+id+"/calendar", &cal); code != 200 {
		t.Fatalf("calendar code %d", code)
	}
	days := cal["days"].([]any)
	if len(days) == 0 {
		t.Fatal("empty calendar")
	}

	var holidays []map[string]any
	if code := getJSON(t, ts.URL+"/api/holidays", &holidays); code != 200 || len(holidays) == 0 {
		t.Fatalf("holidays code=%d n=%d", code, len(holidays))
	}

	// Unknown id -> 404.
	if code := getJSON(t, ts.URL+"/api/instrument/NOPE", nil); code != 404 {
		t.Fatalf("missing instrument code %d, want 404", code)
	}
}

func TestStaticAssetsServed(t *testing.T) {
	_, ts := newTestServer(t)
	for _, p := range []string{"/", "/static/app.js", "/static/styles.css", "/static/index.html"} {
		res, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 {
			t.Errorf("%s -> %d", p, res.StatusCode)
		}
		res.Body.Close()
	}
}
