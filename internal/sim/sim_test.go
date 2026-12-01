package sim

import (
	"testing"

	"interestrecon/internal/dates"
)

func TestGeneratedDatasetShape(t *testing.T) {
	ds := Generate(1000, 7)
	if len(ds.Instruments) != 1000 {
		t.Fatalf("len = %d", len(ds.Instruments))
	}
	ids := map[string]bool{}
	eOMWindowCount, crossLeap := 0, 0
	for _, in := range ds.Instruments {
		if ids[in.ID] {
			t.Fatalf("duplicate id %s", in.ID)
		}
		ids[in.ID] = true
		last := dates.LastDayOfMonth(in.ValueDate.Year(), in.ValueDate.Month()).Day()
		if in.ValueDate.Day() >= last-3 {
			eOMWindowCount++
		}
		// Terms must cross at least one of the leap years when long enough.
		if in.Maturity.Year()-in.ValueDate.Year() >= 4 {
			crossLeap++
		}
		if in.Maturity.Before(in.ValueDate) {
			t.Fatalf("%s matures before value date", in.ID)
		}
		if in.Principal <= 0 || in.RateBPS <= 0 {
			t.Fatalf("%s bad economics", in.ID)
		}
	}
	if eOMWindowCount < 300 {
		t.Fatalf("only %d month-end-window value dates, expected concentrated EOM sampling", eOMWindowCount)
	}
	if crossLeap < 100 {
		t.Fatalf("only %d multi-year instruments crossing leap years", crossLeap)
	}
}

func TestCalendarContainsLongBlock(t *testing.T) {
	cal := BuildCNCalendar(2015, 2030)
	for d := dates.MustParse("2024-10-01"); !d.After(dates.MustParse("2024-10-09")); d = dates.AddDays(d, 1) {
		if cal.IsBusinessDay(d) {
			t.Fatalf("%s should be non-business inside the 9-day block", dates.Format(d))
		}
	}
	// Oct 10 2024 is a Thursday and must be business.
	if !cal.IsBusinessDay(dates.MustParse("2024-10-10")) {
		t.Fatal("2024-10-10 should be business")
	}
}

func TestCalendarDeterministic(t *testing.T) {
	a := BuildCNCalendar(2015, 2030)
	b := BuildCNCalendar(2015, 2030)
	ha, hb := a.Holidays(), b.Holidays()
	if len(ha) != len(hb) {
		t.Fatal("holiday count differs")
	}
	for i := range ha {
		if dates.Key(ha[i]) != dates.Key(hb[i]) {
			t.Fatal("calendar not deterministic")
		}
	}
}
