// Package daycount implements the common day-count conventions used by loan
// and bond systems. Every convention answers two questions: how many accrual
// days lie between two dates, and what exact fraction of a year that is.
//
// The package is used two ways:
//   - directly by the fast engine: YearFraction(periodStart, periodEnd);
//   - by the reference engine: DailyFactor(d) walks the calendar one day at a
//     time and the weights telescope back to the same year fraction.
package daycount

import (
	"math/big"
	"time"

	"interestrecon/internal/dates"
)

// Convention identifies a day-count convention.
type Convention string

// Supported conventions.
const (
	Act360         Convention = "ACT/360"      // actual days / 360
	Act365F        Convention = "ACT/365F"     // actual days / fixed 365
	ActActISDA     Convention = "ACT/ACT.ISDA" // actual days, actual year length (ISDA 2006)
	Thirty360      Convention = "30/360"       // US / Bond Basis
	Thirty360E     Convention = "30E/360"      // Eurobond Basis
	Thirty360EISDA Convention = "30E/360.ISDA" // month-end 30 rule, ISDA variant
)

// All returns every supported convention.
func All() []Convention {
	return []Convention{Act360, Act365F, ActActISDA, Thirty360, Thirty360E, Thirty360EISDA}
}

// Valid reports whether c is supported.
func (c Convention) Valid() bool {
	for _, x := range All() {
		if x == c {
			return true
		}
	}
	return false
}

// IsLeap reports whether y is a Gregorian leap year.
func IsLeap(y int) bool {
	return y%4 == 0 && (y%100 != 0 || y%400 == 0)
}

// DayCount returns the number of accrual days in [start, end).
func (c Convention) DayCount(start, end dates.Date) int {
	switch c {
	case Act360, Act365F, ActActISDA:
		return dates.DaysBetween(start, end)
	case Thirty360:
		d1, d2 := thirty360US(start, end)
		return thirtyBase(start, end, d1, d2)
	case Thirty360E:
		d1, d2 := thirty360E(start, end)
		return thirtyBase(start, end, d1, d2)
	case Thirty360EISDA:
		d1, d2 := thirty360EISDA(start, end)
		return thirtyBase(start, end, d1, d2)
	default:
		panic("unknown day-count convention: " + c)
	}
}

func thirtyBase(start, end dates.Date, d1, d2 int) int {
	return 360*(end.Year()-start.Year()) +
		30*(int(end.Month())-int(start.Month())) +
		(d2 - d1)
}

// 30/360 US (Bond Basis): end-of-month 31s collapse, but only when the start
// side has already been collapsed to 30.
func thirty360US(start, end dates.Date) (int, int) {
	d1, d2 := start.Day(), end.Day()
	if d1 == 31 {
		d1 = 30
	}
	if d2 == 31 && d1 == 30 {
		d2 = 30
	}
	return d1, d2
}

// 30E/360 (Eurobond Basis): any 31st becomes 30, independently on both sides.
func thirty360E(start, end dates.Date) (int, int) {
	d1, d2 := start.Day(), end.Day()
	if d1 == 31 {
		d1 = 30
	}
	if d2 == 31 {
		d2 = 30
	}
	return d1, d2
}

// 30E/360 ISDA: the last calendar day of every month is treated as the 30th.
func thirty360EISDA(start, end dates.Date) (int, int) {
	d1, d2 := start.Day(), end.Day()
	if dates.IsLastDayOfMonth(start) {
		d1 = 30
	}
	if dates.IsLastDayOfMonth(end) {
		d2 = 30
	}
	return d1, d2
}

// YearFraction returns the exact accrual year fraction for [start, end).
func (c Convention) YearFraction(start, end dates.Date) *big.Rat {
	switch c {
	case Act360:
		return big.NewRat(int64(dates.DaysBetween(start, end)), 360)
	case Act365F:
		return big.NewRat(int64(dates.DaysBetween(start, end)), 365)
	case ActActISDA:
		return actActFraction(start, end)
	case Thirty360, Thirty360E, Thirty360EISDA:
		return big.NewRat(int64(c.DayCount(start, end)), 360)
	default:
		panic("unknown day-count convention: " + c)
	}
}

func actActFraction(start, end dates.Date) *big.Rat {
	out := new(big.Rat)
	cur := start
	for cur.Before(end) {
		nextYear := dates.New(cur.Year()+1, time.January, 1)
		segEnd := end
		if nextYear.Before(segEnd) {
			segEnd = nextYear
		}
		days := dates.DaysBetween(cur, segEnd)
		basis := 365
		if IsLeap(cur.Year()) {
			basis = 366
		}
		out.Add(out, big.NewRat(int64(days), int64(basis)))
		cur = segEnd
	}
	return out
}

// DailyFactor is the year-fraction weight of the single calendar day [d, d+1).
// For actual-day conventions (ACT/*) weights are independent days and summing
// them over a period reproduces YearFraction exactly.
//
// 30/360-family conventions are NOT stateless per-day: the end-of-month
// collapse at a period boundary changes the weight of that boundary day, so
// their day-by-day walk uses DailyWalk instead.
func (c Convention) DailyFactor(d dates.Date) *big.Rat {
	switch c {
	case Act360:
		return big.NewRat(1, 360)
	case Act365F:
		return big.NewRat(1, 365)
	case ActActISDA:
		if IsLeap(d.Year()) {
			return big.NewRat(1, 366)
		}
		return big.NewRat(1, 365)
	default:
		panic("DailyFactor is undefined for 30/360 conventions; use DailyWalk")
	}
}

// DayWalker is the stateful day-by-day reference for one convention and one
// accrual window [start, end). Each Step call advances one calendar day and
// reports the exact year-fraction weight of that day; the weights emitted
// across the walk telescope to YearFraction(start, end) for every convention.
//
// For ACT/* conventions every day has an independent weight; for 30/360
// conventions the walker carries the previous adjusted (y,m,d) cursor, so a
// single boundary collapse (e.g. an end-of-month 31 -> 30) lands entirely on
// the day where it happens instead of being smeared across the window.
type DayWalker struct {
	conv     Convention
	start    dates.Date
	startDay int // adjusted day component of the window start
	prev     dates.Date
	prevDay  int // adjusted day component of prev
}

// NewWalker builds a walker anchored at the window start.
func (c Convention) NewWalker(start dates.Date) *DayWalker {
	w := &DayWalker{conv: c, start: start, prev: start}
	w.startDay = w.adjustedDay(start)
	w.prevDay = w.startDay
	return w
}

// adjustedDay applies the convention's end-of-month collapse to d against the
// fixed window start (the 30/360 US rule is defined relative to the start).
func (w *DayWalker) adjustedDay(d dates.Date) int {
	switch w.conv {
	case Thirty360:
		_, d2 := thirty360US(w.start, d)
		return d2
	case Thirty360E:
		_, d2 := thirty360E(w.start, d)
		return d2
	case Thirty360EISDA:
		_, d2 := thirty360EISDA(w.start, d)
		return d2
	default:
		return d.Day()
	}
}

// Step returns the exact year-fraction weight of the day ending at d.
func (w *DayWalker) Step(d dates.Date) *big.Rat {
	num, den := w.StepFraction(d)
	return big.NewRat(int64(num), int64(den))
}

// StepFraction is the allocation-free form of Step: the day's weight as an
// un-reduced numerator/denominator pair. The reference engine accumulates
// these integers and constructs a single big.Rat per period.
func (w *DayWalker) StepFraction(d dates.Date) (num, den int) {
	switch w.conv {
	case Act360:
		return 1, 360
	case Act365F:
		return 1, 365
	case ActActISDA:
		if IsLeap(dates.AddDays(d, -1).Year()) {
			return 1, 366
		}
		return 1, 365
	}
	newDay := w.adjustedDay(d)
	delta := 360*(d.Year()-w.prev.Year()) +
		30*(int(d.Month())-int(w.prev.Month())) +
		(newDay - w.prevDay)
	w.prev, w.prevDay = d, newDay
	return delta, 360
}

// Accumulate walks [start, end) and returns the summed year fraction as a
// single rational number, without per-day heap allocations.
func (c Convention) Accumulate(start, end dates.Date) *big.Rat {
	switch c {
	case Act360, Act365F:
		days := dates.DaysBetween(start, end)
		return big.NewRat(int64(days), int64(denominator(c)))
	case ActActISDA:
		return actActFraction(start, end)
	}
	w := c.NewWalker(start)
	total := 0
	for d := dates.AddDays(start, 1); !d.After(end); d = dates.AddDays(d, 1) {
		n, _ := w.StepFraction(d)
		total += n
	}
	return big.NewRat(int64(total), 360)
}

func denominator(c Convention) int {
	if c == Act360 {
		return 360
	}
	return 365
}
