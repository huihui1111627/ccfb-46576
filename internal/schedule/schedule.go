// Package schedule builds repayment/coupon period schedules. It captures the
// two places systems disagree about month-end handling:
//
//   - how the *unadjusted* anniversary dates are generated (EOM policy), and
//   - how those dates are then moved for holidays (business-day convention,
//     see package calendar).
package schedule

import (
	"time"

	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
)

// EOMPolicy controls unadjusted anniversary-date generation for month-end starts.
type EOMPolicy string

// Supported EOM policies.
const (
	// EOMClamp: anchor based add-month, day clamped to target month length.
	// Jan 31 -> Feb 28 -> Mar 31.
	EOMClamp EOMPolicy = "CLAMP"
	// EOMSticky: every month-end start stays on the last day of each month.
	// Jan 31 -> Feb 28 -> Mar 31 (differs from clamp in long/short month
	// chains, e.g. Jan 30: clamp keeps day 30, sticky moves to month end).
	EOMSticky EOMPolicy = "STICKY_EOM"
	// EOMLastDay30: every period end is the 30th (or month end when shorter);
	// this models systems that force month-end onto the 30/360 calendar.
	EOMLastDay30 EOMPolicy = "LAST_DAY_30"
)

// AllEOMPolicy lists every supported EOM policy.
func AllEOMPolicy() []EOMPolicy {
	return []EOMPolicy{EOMClamp, EOMSticky, EOMLastDay30}
}

// FrequencyMonths is the period length in months (1=monthly, 3=quarterly,
// 6=semi-annual, 12=annual).
type FrequencyMonths int

// Period is one accrual period. Accrual dates are half-open [AccrualStart,
// AccrualEnd); the pay date is derived separately.
type Period struct {
	Index        int
	UnadjStart   dates.Date
	UnadjEnd     dates.Date
	AccrualStart dates.Date
	AccrualEnd   dates.Date
	PayDate      dates.Date
}

// Spec describes how to build a schedule.
type Spec struct {
	ValueDate dates.Date
	Maturity  dates.Date
	Frequency FrequencyMonths
	EOM       EOMPolicy
	Cal       *calendar.Calendar
	PayBDC    calendar.BusinessDayConvention
	// AdjustAccrual: when true the accrual end follows the adjusted pay date
	// (so a following-adjustment adds accrual days); when false accrual dates
	// stay unadjusted and only the cash-flow date moves.
	AdjustAccrual bool
}

// Generate builds the full period list.
func Generate(s Spec) []Period {
	step := int(s.Frequency)
	if step <= 0 {
		step = 1
	}
	// Advance one full period at a time regardless of the chain position.
	stepMonths := step
	startIsEOM := dates.IsLastDayOfMonth(s.ValueDate)

	// Unadjusted period-end anchors. The chain carries the value-date anchor
	// day and EOM state explicitly: after Jan 31 -> Feb 28 the chain must
	// still remember the anchor day 31 (clamp restores it in March) and the
	// month-end origin (sticky stays on month ends forever).
	var anchors []dates.Date
	d := s.ValueDate
	anchorDay := s.ValueDate.Day()
	for {
		d = advanceMonth(d, stepMonths, anchorDay, s.EOM, startIsEOM)
		if !d.Before(s.Maturity) {
			anchors = append(anchors, s.Maturity)
			break
		}
		anchors = append(anchors, d)
	}

	periods := make([]Period, 0, len(anchors))
	prevEnd := s.ValueDate
	prevAdjEnd := s.ValueDate
	for i, unadjEnd := range anchors {
		unadjStart := prevEnd
		adjEnd := s.Cal.Adjust(unadjEnd, s.PayBDC)

		p := Period{
			Index:      i + 1,
			UnadjStart: unadjStart,
			UnadjEnd:   unadjEnd,
			PayDate:    adjEnd,
		}
		if s.AdjustAccrual {
			// Only the end of an accrual window follows the holiday
			// adjustment; the start chains from the previous period's
			// adjusted end (first period: the untouched value date).
			p.AccrualStart = prevAdjEnd
			p.AccrualEnd = adjEnd
		} else {
			p.AccrualStart = unadjStart
			p.AccrualEnd = unadjEnd
		}
		periods = append(periods, p)
		prevEnd = unadjEnd
		prevAdjEnd = adjEnd
	}
	return periods
}

func advanceMonth(d dates.Date, n, anchorDay int, policy EOMPolicy, startIsEOM bool) dates.Date {
	switch policy {
	case EOMClamp:
		// Anchor based: the value-date day is preserved along the whole chain,
		// clamped to the target month length. Jan 31 -> Feb 28 -> Mar 31
		// because the anchor day 31 becomes valid again in March.
		t := addMonthsFirstOfMonth(d, n)
		last := dates.LastDayOfMonth(t.Year(), t.Month()).Day()
		day := anchorDay
		if day > last {
			day = last
		}
		return dates.New(t.Year(), t.Month(), day)
	case EOMSticky:
		// Sticky: a chain that started on a month end stays on month ends
		// forever (Feb 28/29 included); non-EOM chains use anchor clamping.
		if startIsEOM {
			t := addMonthsFirstOfMonth(d, n)
			return dates.LastDayOfMonth(t.Year(), t.Month())
		}
		return dates.AddMonthClamped(d, n)
	case EOMLastDay30:
		return dates.AddMonthTarget30(d, n)
	default:
		panic("unknown EOM policy: " + policy)
	}
}

// addMonthsFirstOfMonth performs pure month arithmetic on the first-of-month
// anchor, avoiding Go 1.27's component-normalising AddDate behaviour.
func addMonthsFirstOfMonth(d dates.Date, n int) dates.Date {
	y := d.Year()
	m := int(d.Month()) + n
	for m > 12 {
		m -= 12
		y++
	}
	for m < 1 {
		m += 12
		y--
	}
	return dates.New(y, time.Month(m), 1)
}
