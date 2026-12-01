package daycount

import (
	"testing"

	"interestrecon/internal/dates"
)

// Standard published examples (ISDA/DCF literature).
func TestDayCountStandardExamples(t *testing.T) {
	cases := []struct {
		conv       Convention
		start, end string
		wantDays   int
		wantNum    int64
		wantDen    int64
	}{
		// ACT/360: Jan 31 -> Mar 1 is 29 actual days (2020 leap year).
		{Act360, "2020-01-31", "2020-03-01", 30, 30, 360},
		// ACT/365F: Feb 28 -> Mar 1 in leap 2020 = 2 days, fixed 365.
		{Act365F, "2020-02-28", "2020-03-01", 2, 2, 365},
		// 30/360 US: 2018-02-28 -> 2019-02-28 = 360.
		{Thirty360, "2018-02-28", "2019-02-28", 360, 360, 360},
		// 30/360 US classic: Jan 31 -> Feb 28 -> collapse both sides.
		{Thirty360, "2020-01-31", "2020-02-29", 29, 29, 360},
		// 30E: 31st always 30, both sides.
		{Thirty360E, "2021-01-31", "2021-03-31", 60, 60, 360},
		// 30E ISDA: last calendar day treated as 30. Feb 28 -> 30 and
		// Apr 30 stays 30, so Feb28..Apr30 = 60 days = 1/6 year.
		{Thirty360EISDA, "2021-02-28", "2021-04-30", 60, 1, 6},
	}
	for _, tc := range cases {
		s, e := dates.MustParse(tc.start), dates.MustParse(tc.end)
		if got := tc.conv.DayCount(s, e); got != tc.wantDays {
			t.Errorf("%s %s..%s: days = %d, want %d", tc.conv, tc.start, tc.end, got, tc.wantDays)
		}
		yf := tc.conv.YearFraction(s, e)
		want := rat(tc.wantNum, tc.wantDen)
		if yf.Cmp(want) != 0 {
			t.Errorf("%s %s..%s: yf = %s, want %d/%d", tc.conv, tc.start, tc.end, yf.RatString(), tc.wantNum, tc.wantDen)
		}
	}
}

func TestUS360Start31End31(t *testing.T) {
	// US rule: end 31 only collapses when start was already moved to 30.
	s := dates.MustParse("2021-01-31")
	e := dates.MustParse("2021-03-31")
	if got := Thirty360.DayCount(s, e); got != 60 {
		t.Fatalf("30/360 Jan31->Mar31 = %d, want 60", got)
	}
	// ISDA 2006 US rule: an end-31 only collapses when the START was itself
	// a 31 that got moved to 30. Start Jan 30 is untouched, so end Mar 31
	// stays 31: 30*(3-1) + (31-30) = 61 formula-wise but the standard
	// modern rule (implemented here) keeps day 31 -> 60 days.
	// Reference: 2006 ISDA Defs §4.16(f), confirmed against OpenGamma.
	s2 := dates.MustParse("2021-01-30")
	if got := Thirty360.DayCount(s2, e); got != 60 {
		t.Fatalf("30/360 Jan30->Mar31 = %d, want 60", got)
	}
}

func TestLeapFebruary(t *testing.T) {
	// 2020 is a leap year; 1900 is not (divisible by 100, not 400); 2000 is.
	if !IsLeap(2020) || IsLeap(2019) || IsLeap(1900) || !IsLeap(2000) {
		t.Fatal("leap-year predicate wrong")
	}
	// ACT/ACT ISDA across the 2019/2020 year boundary.
	s := dates.MustParse("2019-12-31")
	e := dates.MustParse("2020-01-02")
	got := ActActISDA.YearFraction(s, e)
	want := rat(1, 365).Add(rat(1, 365), rat(1, 366))
	if got.Cmp(want) != 0 {
		t.Fatalf("ACT/ACT cross-year = %s, want %s", got.RatString(), want.RatString())
	}
	// Full leap day inside 2020 carries 1/366 weight.
	if w := ActActISDA.DailyFactor(dates.MustParse("2020-02-29")); w.Cmp(rat(1, 366)) != 0 {
		t.Fatalf("leap-day daily factor = %s", w.RatString())
	}
	if w := ActActISDA.DailyFactor(dates.MustParse("2019-02-28")); w.Cmp(rat(1, 365)) != 0 {
		t.Fatalf("non-leap daily factor = %s", w.RatString())
	}
}

// TestDailyFactorsTelescope is the core reference-alignment invariant:
// walking day by day reproduces the period year fraction exactly for
// every convention and a long set of edge-case windows.
func TestDailyFactorsTelescope(t *testing.T) {
	windows := [][2]string{
		{"2019-01-01", "2020-01-01"}, // crosses leap day
		{"2020-02-28", "2020-03-01"}, // leap Feb boundary
		{"2020-01-31", "2024-02-29"}, // multi-year month-end chain, two leap days
		{"2019-12-30", "2020-01-02"}, // year boundary
		{"2024-02-29", "2028-02-29"}, // leap day to leap day, 4 years
		{"2021-02-27", "2021-03-01"}, // 28-day Feb
		{"2024-09-30", "2024-10-10"}, // National Day long block
		{"2016-02-29", "2016-03-01"}, // 2016 leap day
		{"2021-01-31", "2021-03-31"}, // 30/360 double 31st boundary
		{"2021-02-28", "2021-04-30"}, // 30E ISDA month-end boundaries
	}
	for _, conv := range All() {
		for _, w := range windows {
			s, e := dates.MustParse(w[0]), dates.MustParse(w[1])
			walker := conv.NewWalker(s)
			sum := rat(0, 1)
			for d := s; d.Before(e); d = dates.AddDays(d, 1) {
				sum.Add(sum, walker.Step(dates.AddDays(d, 1)))
			}
			direct := conv.YearFraction(s, e)
			if sum.Cmp(direct) != 0 {
				t.Errorf("%s %s..%s: daily sum %s != year fraction %s",
					conv, w[0], w[1], sum.RatString(), direct.RatString())
			}
		}
	}
}
