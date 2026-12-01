package schedule

import (
	"testing"

	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
)

func TestEOMPoliciesJanuary31Chain(t *testing.T) {
	// Jan 31 start, quarterly schedule. The three policies diverge:
	//   clamp:     Jan31 -> Apr30 -> Jul31 (clamp then restore 31)
	//   sticky:    Jan31 -> Apr30 -> Jul31
	//   lastday30: Jan30 -> Apr30 -> Jul30
	cal := calendar.New("EMPTY", nil)
	start := dates.MustParse("2021-01-31")
	mat := dates.MustParse("2022-01-29")

	for _, tc := range []struct {
		policy EOMPolicy
		want   []string
	}{
		{EOMClamp, []string{"2021-04-30", "2021-07-31", "2021-10-31", "2022-01-29"}},
		{EOMSticky, []string{"2021-04-30", "2021-07-31", "2021-10-31", "2022-01-29"}},
		{EOMLastDay30, []string{"2021-04-30", "2021-07-30", "2021-10-30", "2022-01-29"}},
	} {
		ps := Generate(Spec{ValueDate: start, Maturity: mat, Frequency: 3, EOM: tc.policy, Cal: cal, PayBDC: calendar.BDCUnadjusted})
		if len(ps) != len(tc.want) {
			t.Fatalf("%s: %d periods, want %d", tc.policy, len(ps), len(tc.want))
		}
		for i, w := range tc.want {
			if dates.Format(ps[i].UnadjEnd) != w {
				t.Errorf("%s period %d end = %s, want %s", tc.policy, i+1, dates.Format(ps[i].UnadjEnd), w)
			}
		}
	}
}

func TestClampVsStickyOnDay30Start(t *testing.T) {
	// Non-EOM value date (Jan 30). The two policies genuinely diverge through
	// a short month:
	//   clamp (anchor day 30): Jan30 -> Feb28 -> Mar30 (anchor restored)
	//   sticky (plain add-month): Jan30 -> Feb28 -> Mar28
	cal := calendar.New("EMPTY", nil)
	start := dates.MustParse("2021-01-30")
	mat := dates.MustParse("2021-04-30")
	clamp := Generate(Spec{ValueDate: start, Maturity: mat, Frequency: 1, EOM: EOMClamp, Cal: cal, PayBDC: calendar.BDCUnadjusted})
	sticky := Generate(Spec{ValueDate: start, Maturity: mat, Frequency: 1, EOM: EOMSticky, Cal: cal, PayBDC: calendar.BDCUnadjusted})
	wantClamp := []string{"2021-02-28", "2021-03-30", "2021-04-30"}
	wantSticky := []string{"2021-02-28", "2021-03-28", "2021-04-28"}
	for i, w := range wantClamp {
		if dates.Format(clamp[i].UnadjEnd) != w {
			t.Fatalf("clamp period %d = %s, want %s", i+1, dates.Format(clamp[i].UnadjEnd), w)
		}
	}
	for i, w := range wantSticky {
		if dates.Format(sticky[i].UnadjEnd) != w {
			t.Fatalf("sticky period %d = %s, want %s", i+1, dates.Format(sticky[i].UnadjEnd), w)
		}
	}
}

func TestStickyHitsMonthEndFromDay31(t *testing.T) {
	// Sticky EOM: Jan 31 start -> every period end is a true month end,
	// including Feb 28 and Apr 30.
	cal := calendar.New("EMPTY", nil)
	ps := Generate(Spec{
		ValueDate: dates.MustParse("2021-01-31"), Maturity: dates.MustParse("2021-05-30"),
		Frequency: 1, EOM: EOMSticky, Cal: cal, PayBDC: calendar.BDCUnadjusted,
	})
	want := []string{"2021-02-28", "2021-03-31", "2021-04-30", "2021-05-30"}
	for i, w := range want {
		if dates.Format(ps[i].UnadjEnd) != w {
			t.Fatalf("sticky period %d = %s, want %s", i+1, dates.Format(ps[i].UnadjEnd), w)
		}
	}
	for i := 0; i < len(want)-1; i++ {
		if !dates.IsLastDayOfMonth(ps[i].UnadjEnd) {
			t.Fatalf("sticky period %d not month end", i+1)
		}
	}
}

func TestClampRestoresDay31AfterShortMonth(t *testing.T) {
	// The defining clamp behaviour: Jan 31 -> Feb 28 (clamped) -> Mar 31
	// (day 31 restored), whereas sticky reaches Mar 31 via the EOM rule.
	cal := calendar.New("EMPTY", nil)
	ps := Generate(Spec{
		ValueDate: dates.MustParse("2021-01-31"), Maturity: dates.MustParse("2021-04-29"),
		Frequency: 1, EOM: EOMClamp, Cal: cal, PayBDC: calendar.BDCUnadjusted,
	})
	want := []string{"2021-02-28", "2021-03-31", "2021-04-29"}
	for i, w := range want {
		if dates.Format(ps[i].UnadjEnd) != w {
			t.Fatalf("clamp period %d = %s, want %s", i+1, dates.Format(ps[i].UnadjEnd), w)
		}
	}
}

func TestAdjustedAccrualFlag(t *testing.T) {
	// Oct 1 2024 (Tue) is a holiday in the CN calendar. Following moves it to
	// the first business day after the long block; with AdjustAccrual the
	// accrual end moves too, without it only the pay date moves.
	cal := calendar.New("CN", []dates.Date{
		dates.MustParse("2024-10-01"), dates.MustParse("2024-10-02"),
		dates.MustParse("2024-10-03"), dates.MustParse("2024-10-04"),
	})
	base := Spec{
		ValueDate: dates.MustParse("2024-09-01"), Maturity: dates.MustParse("2024-11-01"),
		Frequency: 1, EOM: EOMClamp, Cal: cal, PayBDC: calendar.BDCFollowing,
	}
	withAdjSpec := base
	withAdjSpec.AdjustAccrual = true
	withAdj := Generate(withAdjSpec)
	p := withAdj[0] // Sep 1 -> unadjusted Oct 1
	if dates.Format(p.UnadjEnd) != "2024-10-01" {
		t.Fatalf("unadj end = %s", dates.Format(p.UnadjEnd))
	}
	if dates.Format(p.PayDate) != "2024-10-07" {
		t.Fatalf("pay date = %s, want 2024-10-07", dates.Format(p.PayDate))
	}
	if dates.Format(p.AccrualEnd) != "2024-10-07" {
		t.Fatalf("adjusted accrual end = %s, want 2024-10-07", dates.Format(p.AccrualEnd))
	}

	noAdj := Generate(func() Spec { s := base; s.AdjustAccrual = false; return s }())
	if dates.Format(noAdj[0].AccrualEnd) != "2024-10-01" {
		t.Fatalf("unadjusted accrual end = %s, want 2024-10-01", dates.Format(noAdj[0].AccrualEnd))
	}
	if dates.Format(noAdj[0].PayDate) != "2024-10-07" {
		t.Fatalf("pay date = %s, want 2024-10-07", dates.Format(noAdj[0].PayDate))
	}
}

func TestLeapFebruaryMonthEndSchedule(t *testing.T) {
	cal := calendar.New("EMPTY", nil)
	// Jan 31 2020 monthly: Feb 29 (leap) then Mar 31, short final Apr 29.
	ps := Generate(Spec{
		ValueDate: dates.MustParse("2020-01-31"), Maturity: dates.MustParse("2020-04-29"),
		Frequency: 1, EOM: EOMClamp, Cal: cal, PayBDC: calendar.BDCUnadjusted,
	})
	want := []string{"2020-02-29", "2020-03-31", "2020-04-29"}
	for i, w := range want {
		if dates.Format(ps[i].UnadjEnd) != w {
			t.Fatalf("period %d = %s, want %s", i+1, dates.Format(ps[i].UnadjEnd), w)
		}
	}
}
