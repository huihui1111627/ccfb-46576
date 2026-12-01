package recon

import (
	"testing"

	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
	"interestrecon/internal/daycount"
	"interestrecon/internal/engine"
	"interestrecon/internal/money"
	"interestrecon/internal/schedule"
)

func testInstrument() engine.Instrument {
	return engine.Instrument{
		ID: "X1", ProductID: "P00", Kind: engine.Loan,
		Principal: money.FromCents(8_888_888_88), RateBPS: 513,
		ValueDate: dates.MustParse("2023-01-31"), Maturity: dates.MustParse("2025-01-31"),
		Frequency: 3,
	}
}

func holidayCal() *calendar.Calendar {
	hol := []dates.Date{}
	d := dates.MustParse("2024-10-01")
	for i := 0; i < 7; i++ {
		hol = append(hol, d)
		d = dates.AddDays(d, 1)
	}
	hol = append(hol, dates.MustParse("2023-05-01"), dates.MustParse("2024-05-01"))
	return calendar.New("CN", hol)
}

// Stage deltas must telescope to the full A-vs-B difference for every period.
func TestStageDeltasTelescope(t *testing.T) {
	cal := holidayCal()
	in := testInstrument()
	cfgA := engine.Config{Name: "A", DayCount: daycount.Act360, EOM: schedule.EOMSticky,
		PayBDC: calendar.BDCFollowing, AdjustAccrual: true, Rounding: money.RoundHalfUp}
	cfgB := engine.Config{Name: "B", DayCount: daycount.Thirty360, EOM: schedule.EOMClamp,
		PayBDC: calendar.BDCPreceding, AdjustAccrual: false, Rounding: money.RoundTrunc}

	diff := Compare(in, cfgA, cfgB, cal)
	for _, p := range diff.Periods {
		var sum int64
		for _, c := range AllCauses() {
			sum += p.StageDeltaCents[c]
		}
		if sum != p.TotalDeltaCents {
			t.Fatalf("period %d: stage sum %d != total delta %d", p.Index, sum, p.TotalDeltaCents)
		}
	}
}

// A single isolated difference must attribute exactly one cause.
func TestSingleCauseAttribution(t *testing.T) {
	cal := holidayCal()
	in := testInstrument()
	base := engine.Config{Name: "A", DayCount: daycount.Act365F, EOM: schedule.EOMClamp,
		PayBDC: calendar.BDCUnadjusted, AdjustAccrual: false, Rounding: money.RoundHalfUp}

	t.Run("daycount only", func(t *testing.T) {
		b := base
		b.Name, b.DayCount = "B", daycount.Act360
		diff := Compare(in, base, b, cal)
		if len(diff.CausesPresent) != 1 || !diff.CausesPresent[CauseDayCount] {
			t.Fatalf("causes = %v", diff.CausesPresent)
		}
	})

	t.Run("rounding only", func(t *testing.T) {
		b := base
		b.Name, b.Rounding = "B", money.RoundTrunc
		diff := Compare(in, base, b, cal)
		if len(diff.CausesPresent) != 1 || !diff.CausesPresent[CauseRounding] {
			t.Fatalf("causes = %v", diff.CausesPresent)
		}
	})

	t.Run("holiday BDC only", func(t *testing.T) {
		a := base
		a.PayBDC = calendar.BDCFollowing
		b := a
		b.Name, b.PayBDC = "B", calendar.BDCPreceding
		diff := Compare(in, a, b, cal)
		_, hasHoliday := diff.CausesPresent[CauseHoliday]
		if !hasHoliday {
			t.Fatalf("expected HOLIDAY_ADJ, got %v", diff.CausesPresent)
		}
		for c := range diff.CausesPresent {
			if c != CauseHoliday {
				t.Fatalf("unexpected cause %s", c)
			}
		}
	})

	t.Run("adjusted accrual only", func(t *testing.T) {
		a := base
		a.PayBDC, a.AdjustAccrual = calendar.BDCFollowing, true
		b := a
		b.Name, b.AdjustAccrual = "B", false
		diff := Compare(in, a, b, cal)
		if len(diff.CausesPresent) != 1 || !diff.CausesPresent[CauseAdjustAccr] {
			t.Fatalf("causes = %v", diff.CausesPresent)
		}
	})
}

// Identical configs produce a zero diff.
func TestIdenticalConfigsZeroDiff(t *testing.T) {
	cal := holidayCal()
	in := testInstrument()
	cfg := engine.Config{Name: "A", DayCount: daycount.Act365F, EOM: schedule.EOMClamp,
		PayBDC: calendar.BDCFollowing, AdjustAccrual: false, Rounding: money.RoundHalfUp}
	diff := Compare(in, cfg, cfg, cal)
	if diff.TotalDelta != 0 || len(diff.CausesPresent) != 0 {
		t.Fatalf("identical configs produced diff: delta=%d causes=%v", diff.TotalDelta, diff.CausesPresent)
	}
}
