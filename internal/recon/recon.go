// Package recon compares two system calculations for the same instrument and
// attributes every difference to one of five root causes: day-count
// convention, month-end (EOM) policy, holiday adjustment, adjusted-accrual
// treatment, or cent rounding.
//
// Attribution is done as a sequential "stage" decomposition: starting from
// system A's convention set, one setting at a time is replaced by system B's
// setting; the interest delta produced at each stage belongs to that cause.
// The stage deltas therefore telescope to the full A-vs-B difference.
package recon

import (
	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
	"interestrecon/internal/daycount"
	"interestrecon/internal/engine"
	"interestrecon/internal/money"
	"interestrecon/internal/schedule"
)

// Cause is an attributed root cause of a difference.
type Cause string

// Root-cause labels.
const (
	CauseDayCount   Cause = "DAY_COUNT"
	CauseEOM        Cause = "EOM_POLICY"
	CauseHoliday    Cause = "HOLIDAY_ADJ"
	CauseAdjustAccr Cause = "ADJUSTED_ACCRUAL"
	CauseRounding   Cause = "ROUNDING"
)

// AllCauses lists every attributable cause in stage order.
func AllCauses() []Cause {
	return []Cause{CauseDayCount, CauseEOM, CauseHoliday, CauseAdjustAccr, CauseRounding}
}

// PeriodDiff is the attributed comparison of one period index.
type PeriodDiff struct {
	Index           int
	AUnadjStart     dates.Date
	AUnadjEnd       dates.Date
	BUnadjStart     dates.Date
	BUnadjEnd       dates.Date
	APayDate        dates.Date
	BPayDate        dates.Date
	AAccrualStart   dates.Date
	AAccrualEnd     dates.Date
	BAccrualStart   dates.Date
	BAccrualEnd     dates.Date
	ADays           int
	BDays           int
	ABookedCents    int64
	BBookedCents    int64
	TotalDeltaCents int64 // B - A, booked
	StageDeltaCents map[Cause]int64
	// Date-level attribution (counts, not money).
	PayDateMoved     bool
	AccrualDatesDiff bool
	UnadjDatesDiff   bool
}

// InstrumentDiff is the full comparison for one instrument.
type InstrumentDiff struct {
	InstrumentID string
	ProductID    string
	Periods      []PeriodDiff
	TotalACents  int64
	TotalBCents  int64
	TotalDelta   int64 // B - A booked cents
	// Aggregated stage deltas across periods, in cents.
	CauseCents map[Cause]int64
	// Set of causes with any non-zero contribution (money or dates).
	CausesPresent map[Cause]bool
	ExtraPeriods  int // |periodsB| - |periodsA| if schedules split differently
}

func newStageConfig(a, b engine.Config, stage int) engine.Config {
	c := a
	if stage >= 1 {
		c.DayCount = b.DayCount
	}
	if stage >= 2 {
		c.EOM = b.EOM
	}
	if stage >= 3 {
		c.PayBDC = b.PayBDC
	}
	if stage >= 4 {
		c.AdjustAccrual = b.AdjustAccrual
	}
	if stage >= 5 {
		c.Rounding = b.Rounding
	}
	return c
}

// Compare calculates A, B and the four intermediate stage configs, then
// attributes period-level and instrument-level differences.
func Compare(in engine.Instrument, cfgA, cfgB engine.Config, cal *calendar.Calendar) InstrumentDiff {
	resA := engine.Calculate(in, cfgA, cal)
	resB := engine.Calculate(in, cfgB, cal)

	// Stage results: stage[0]=A ... stage[5]=B.
	stages := make([]engine.Result, 6)
	for k := range stages {
		stages[k] = engine.Calculate(in, newStageConfig(cfgA, cfgB, k), cal)
	}

	n := len(resA.Periods)
	if len(resB.Periods) < n {
		n = len(resB.Periods)
	}
	diff := InstrumentDiff{
		InstrumentID:  in.ID,
		ProductID:     in.ProductID,
		CauseCents:    map[Cause]int64{},
		CausesPresent: map[Cause]bool{},
		ExtraPeriods:  len(resB.Periods) - len(resA.Periods),
	}
	for _, c := range AllCauses() {
		diff.CauseCents[c] = 0
	}

	for i := 0; i < n; i++ {
		pa, pb := resA.Periods[i], resB.Periods[i]
		pd := PeriodDiff{
			Index:       i + 1,
			AUnadjStart: pa.UnadjStart, AUnadjEnd: pa.UnadjEnd,
			BUnadjStart: pb.UnadjStart, BUnadjEnd: pb.UnadjEnd,
			APayDate: pa.PayDate, BPayDate: pb.PayDate,
			AAccrualStart: pa.AccrualStart, AAccrualEnd: pa.AccrualEnd,
			BAccrualStart: pb.AccrualStart, BAccrualEnd: pb.AccrualEnd,
			ADays: pa.DayCount, BDays: pb.DayCount,
			ABookedCents: pa.BookedCents, BBookedCents: pb.BookedCents,
			TotalDeltaCents: pb.BookedCents - pa.BookedCents,
			StageDeltaCents: map[Cause]int64{},
		}
		pd.PayDateMoved = dates.Key(pa.PayDate) != dates.Key(pb.PayDate)
		pd.AccrualDatesDiff = dates.Key(pa.AccrualStart) != dates.Key(pb.AccrualStart) ||
			dates.Key(pa.AccrualEnd) != dates.Key(pb.AccrualEnd)
		pd.UnadjDatesDiff = dates.Key(pa.UnadjStart) != dates.Key(pb.UnadjStart) ||
			dates.Key(pa.UnadjEnd) != dates.Key(pb.UnadjEnd)

		prev := pa.BookedCents
		for k, cause := range AllCauses() {
			d := stages[k+1].Periods[i].BookedCents - prev
			pd.StageDeltaCents[cause] = d
			diff.CauseCents[cause] += d
			if d != 0 {
				diff.CausesPresent[cause] = true
			}
			prev = stages[k+1].Periods[i].BookedCents
		}
		// Non-monetary date attribution.
		if pd.UnadjDatesDiff && (cfgA.EOM != cfgB.EOM) {
			diff.CausesPresent[CauseEOM] = true
		}
		if pd.PayDateMoved && (cfgA.PayBDC != cfgB.PayBDC) {
			diff.CausesPresent[CauseHoliday] = true
		}
		if pd.AccrualDatesDiff && (cfgA.AdjustAccrual != cfgB.AdjustAccrual) {
			diff.CausesPresent[CauseAdjustAccr] = true
		}
		diff.Periods = append(diff.Periods, pd)
	}

	diff.TotalACents = resA.TotalBooked.Cents()
	diff.TotalBCents = resB.TotalBooked.Cents()
	diff.TotalDelta = diff.TotalBCents - diff.TotalACents
	return diff
}

// ConfigSummary is a compact display form of a system config.
type ConfigSummary struct {
	Name          string
	DayCount      daycount.Convention
	EOM           schedule.EOMPolicy
	PayBDC        calendar.BusinessDayConvention
	AdjustAccrual bool
	Rounding      money.Rounding
}

// Summarize converts a config for API/UI rendering.
func Summarize(c engine.Config) ConfigSummary {
	return ConfigSummary{
		Name: c.Name, DayCount: c.DayCount, EOM: c.EOM,
		PayBDC: c.PayBDC, AdjustAccrual: c.AdjustAccrual, Rounding: c.Rounding,
	}
}

