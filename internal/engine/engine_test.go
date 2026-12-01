package engine

import (
	"testing"

	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
	"interestrecon/internal/daycount"
	"interestrecon/internal/money"
	"interestrecon/internal/schedule"
)

func sampleInstrument() Instrument {
	return Instrument{
		ID: "T1", ProductID: "P", Kind: Loan,
		Principal: money.FromCents(1_000_000_00), // 1,000,000.00
		RateBPS:   450,                           // 4.5%
		ValueDate: dates.MustParse("2020-01-31"),
		Maturity:  dates.MustParse("2021-01-31"),
		Frequency: 3,
	}
}

func standardCfg(dc daycount.Convention) Config {
	return Config{
		Name: "t", DayCount: dc, EOM: schedule.EOMClamp,
		PayBDC: calendar.BDCUnadjusted, AdjustAccrual: false, Rounding: money.RoundHalfUp,
	}
}

// Every period of every convention must match the day-by-day reference exactly.
func TestFormulaMatchesReferenceAllConventions(t *testing.T) {
	cal := calendar.New("EMPTY", nil)
	in := sampleInstrument()
	for _, dc := range daycount.All() {
		res := Calculate(in, standardCfg(dc), cal)
		if err := CheckAll(in, res); err != nil {
			t.Fatalf("%s: %v", dc, err)
		}
	}
}

// Hand-computed ACT/360 one-period interest: 1m * 4.5% * 30/360 = 3750.00.
func TestHandComputedAct360(t *testing.T) {
	cal := calendar.New("EMPTY", nil)
	in := Instrument{
		ID: "H", Principal: money.FromCents(1_000_000_00), RateBPS: 450,
		ValueDate: dates.MustParse("2020-01-01"), Maturity: dates.MustParse("2020-01-31"),
		Frequency: 12,
	}
	res := Calculate(in, standardCfg(daycount.Act360), cal)
	if len(res.Periods) != 1 {
		t.Fatalf("periods = %d", len(res.Periods))
	}
	if res.Periods[0].BookedCents != 3750_00 {
		t.Fatalf("interest = %d cents, want 375000", res.Periods[0].BookedCents)
	}
	if res.Periods[0].DayCount != 30 {
		t.Fatalf("days = %d, want 30", res.Periods[0].DayCount)
	}
}

// Rounding actually produces fractional-cent differences between modes.
func TestRoundingModesDiffer(t *testing.T) {
	cal := calendar.New("EMPTY", nil)
	// Search principals until a fractional-cent interest appears: monthly
	// ACT/365F periods with odd principals virtually always produce one.
	var in Instrument
	var up, tr Result
	found := false
	for _, cents := range []int64{333_333_33, 101_010_17, 271_828_18, 999_999_99, 123_456_79} {
		candidate := Instrument{
			ID: "R", Principal: money.FromCents(cents), RateBPS: 477,
			ValueDate: dates.MustParse("2021-03-15"), Maturity: dates.MustParse("2022-03-15"),
			Frequency: 1,
		}
		u := Calculate(candidate, func() Config { c := standardCfg(daycount.Act365F); c.Rounding = money.RoundHalfUp; return c }(), cal)
		x := Calculate(candidate, func() Config { c := standardCfg(daycount.Act365F); c.Rounding = money.RoundTrunc; return c }(), cal)
		if u.Periods[0].BookedCents != x.Periods[0].BookedCents {
			in, up, tr, found = candidate, u, x, true
			break
		}
	}
	if !found {
		t.Fatal("no principal produced a rounding-mode difference")
	}
	// Reference still matches both exactly at the pre-rounding level.
	if err := CheckAll(in, up); err != nil {
		t.Fatal(err)
	}
	if err := CheckAll(in, tr); err != nil {
		t.Fatal(err)
	}
}

// Long holiday block: following adjustment with adjusted accrual adds real
// accrual days, and the reference walk covers those extra days too.
func TestLongHolidayAccrualExtension(t *testing.T) {
	hol := []dates.Date{dates.MustParse("2024-09-30")}
	d := dates.MustParse("2024-10-01")
	for i := 0; i < 9; i++ { // Oct 1..9 holidays (Oct 5/6 weekend); Sep30+block = 10 non-business days
		hol = append(hol, d)
		d = dates.AddDays(d, 1)
	}
	cal := calendar.New("CN", hol)
	in := Instrument{
		ID: "L", Principal: money.FromCents(500_000_00), RateBPS: 500,
		ValueDate: dates.MustParse("2024-09-01"), Maturity: dates.MustParse("2024-11-01"),
		Frequency: 1,
	}
	cfg := Config{
		Name: "t", DayCount: daycount.Act365F, EOM: schedule.EOMClamp,
		PayBDC: calendar.BDCFollowing, AdjustAccrual: true, Rounding: money.RoundHalfUp,
	}
	res := Calculate(in, cfg, cal)
	p0 := res.Periods[0]
	if dates.Format(p0.AccrualEnd) != "2024-10-10" {
		t.Fatalf("accrual end = %s, want 2024-10-10", dates.Format(p0.AccrualEnd))
	}
	// Sep 1 -> Oct 10 spans 39 calendar days; the holiday block contributes
	// the extra 9 accrual days vs the unadjusted Sep 1 -> Oct 1 (30 days).
	wantDays := dates.DaysBetween(dates.MustParse("2024-09-01"), dates.MustParse("2024-10-10"))
	if wantDays != 39 {
		t.Fatalf("test setup: calendar span = %d, want 39", wantDays)
	}
	if p0.DayCount != wantDays {
		t.Fatalf("day count = %d, want %d", p0.DayCount, wantDays)
	}
	if err := CheckAll(in, res); err != nil {
		t.Fatal(err)
	}
}
