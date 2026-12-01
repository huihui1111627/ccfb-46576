// Package engine calculates period schedules and interest for one system's
// convention set, and provides an independent day-by-day reference algorithm
// that every fast-path result must match exactly.
package engine

import (
	"fmt"
	"math/big"

	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
	"interestrecon/internal/daycount"
	"interestrecon/internal/money"
	"interestrecon/internal/schedule"
)

// Config is one system's full interest-calculation convention set.
type Config struct {
	Name          string
	DayCount      daycount.Convention
	EOM           schedule.EOMPolicy
	PayBDC        calendar.BusinessDayConvention
	AdjustAccrual bool // do following/preceding adjustments also move accrual dates?
	Rounding      money.Rounding
}

// Kind distinguishes simulated loans from bonds.
type Kind string

// Instrument kinds.
const (
	Loan Kind = "LOAN"
	Bond Kind = "BOND"
)

// Instrument is a loan or bond principal cash-flow description.
type Instrument struct {
	ID        string
	ProductID string
	Kind      Kind
	Principal money.Amount // exact micro-units
	RateBPS   int64        // annual rate in basis points, 450 = 4.50%
	ValueDate dates.Date
	Maturity  dates.Date
	Frequency schedule.FrequencyMonths
}

// PeriodResult is one calculated period.
type PeriodResult struct {
	schedule.Period
	DayCount       int
	YearFraction   *big.Rat
	InterestExact  *big.Rat // exact interest in micro-units
	BookedCents    int64    // interest rounded to cents, in cent-units
	InterestBooked money.Amount
}

// Result is the full calculation for one instrument under one config.
type Result struct {
	InstrumentID string
	Config       Config
	Periods      []PeriodResult
	TotalBooked  money.Amount
}

func rateRat(bps int64) *big.Rat { return big.NewRat(bps, 10000) }

// Calculate runs the fast (formula) path: schedule, day count, one
// multiplication per period, then per-period rounding and summation.
func Calculate(in Instrument, cfg Config, cal *calendar.Calendar) Result {
	periods := schedule.Generate(schedule.Spec{
		ValueDate:     in.ValueDate,
		Maturity:      in.Maturity,
		Frequency:     in.Frequency,
		EOM:           cfg.EOM,
		Cal:           cal,
		PayBDC:        cfg.PayBDC,
		AdjustAccrual: cfg.AdjustAccrual,
	})

	rate := rateRat(in.RateBPS)
	principal := in.Principal.RatMicros()
	out := make([]PeriodResult, 0, len(periods))
	var total money.Amount

	for _, p := range periods {
		yf := cfg.DayCount.YearFraction(p.AccrualStart, p.AccrualEnd)
		exact := new(big.Rat).Mul(principal, rate)
		exact.Mul(exact, yf)
		cents, booked := money.BookToCents(exact, cfg.Rounding)
		total += booked
		out = append(out, PeriodResult{
			Period:         p,
			DayCount:       cfg.DayCount.DayCount(p.AccrualStart, p.AccrualEnd),
			YearFraction:   yf,
			InterestExact:  exact,
			BookedCents:    cents,
			InterestBooked: booked,
		})
	}
	return Result{InstrumentID: in.ID, Config: cfg, Periods: out, TotalBooked: total}
}

// DailyRow is one day of the reference day-by-day accrual.
type DailyRow struct {
	Date           dates.Date
	Weight         *big.Rat // year-fraction weight of this single day
	InterestMicros *big.Rat // exact interest accrued on this day
}

// ReferencePeriod walks [accrualStart, accrualEnd) one calendar day at a time.
// For ACT/* conventions each day has an independent daily factor; for 30/360
// conventions a stateful walker reproduces the boundary-dependent end-of-month
// collapses. Either way, the accumulated weights telescope exactly to the
// formula path's year fraction.
func ReferencePeriod(in Instrument, conv daycount.Convention, accrualStart, accrualEnd dates.Date) []DailyRow {
	rate := rateRat(in.RateBPS)
	principal := in.Principal.RatMicros()
	walker := conv.NewWalker(accrualStart)
	rows := make([]DailyRow, 0, dates.DaysBetween(accrualStart, accrualEnd))
	for d := accrualStart; d.Before(accrualEnd); d = dates.AddDays(d, 1) {
		w := walker.Step(dates.AddDays(d, 1))
		interest := new(big.Rat).Mul(principal, rate)
		interest.Mul(interest, w)
		rows = append(rows, DailyRow{Date: d, Weight: w, InterestMicros: interest})
	}
	return rows
}

// ReferenceMismatch describes a single disagreement between the formula path
// and the day-by-day reference.
type ReferenceMismatch struct {
	PeriodIndex int
	Field       string
	Formula     string
	Reference   string
}

// VerifyAgainstReference recomputes every period day by day and compares both
// the year fraction (telescoping daily weights) and the exact interest. The
// walk accumulates integer day weights without per-day heap allocations; a
// single rational is constructed per period for the comparison.
func VerifyAgainstReference(in Instrument, res Result) []ReferenceMismatch {
	var mm []ReferenceMismatch
	rate := rateRat(in.RateBPS)
	principal := in.Principal.RatMicros()
	for i := range res.Periods {
		p := &res.Periods[i]
		refWeight := res.Config.DayCount.Accumulate(p.AccrualStart, p.AccrualEnd)
		if refWeight.Cmp(p.YearFraction) != 0 {
			mm = append(mm, ReferenceMismatch{
				PeriodIndex: p.Index, Field: "year_fraction",
				Formula: p.YearFraction.RatString(), Reference: refWeight.RatString(),
			})
		}
		refInterest := new(big.Rat).Mul(principal, rate)
		refInterest.Mul(refInterest, refWeight)
		if refInterest.Cmp(p.InterestExact) != 0 {
			mm = append(mm, ReferenceMismatch{
				PeriodIndex: p.Index, Field: "interest_exact",
				Formula: p.InterestExact.RatString(), Reference: refInterest.RatString(),
			})
		}
	}
	return mm
}

// CheckAll is a convenience guard used by tests and the CLI: it fails with a
// descriptive error if any period of any result disagrees with its reference.
func CheckAll(in Instrument, res Result) error {
	if mm := VerifyAgainstReference(in, res); len(mm) > 0 {
		return fmt.Errorf("instrument %s: %d reference mismatch(es), first: %+v", in.ID, len(mm), mm[0])
	}
	return nil
}
