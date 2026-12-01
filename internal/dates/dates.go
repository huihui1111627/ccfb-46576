// Package dates provides a simple UTC calendar-date type built on time.Time.
package dates

import (
	"fmt"
	"time"
)

// Date is a calendar date at UTC midnight. It is an alias of time.Time so the
// full standard-library API (AddDate, Before, Weekday, ...) stays available.
type Date = time.Time

var loc = time.UTC

// New builds a date from year, month and day.
func New(y int, m time.Month, d int) Date {
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// Parse parses an ISO "YYYY-MM-DD" string.
func Parse(s string) (Date, error) {
	t, err := time.ParseInLocation("2006-01-02", s, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("bad date %q: %w", s, err)
	}
	return t, nil
}

// MustParse panics on error; intended for tests and static tables.
func MustParse(s string) Date {
	d, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return d
}

// Format renders the date as YYYY-MM-DD.
func Format(d Date) string { return d.Format("2006-01-02") }

// Key returns the sortable integer key YYYYMMDD.
func Key(d Date) int {
	return d.Year()*10000 + int(d.Month())*100 + d.Day()
}

// AddDays returns the date n calendar days later (n may be negative).
func AddDays(d Date, n int) Date { return d.AddDate(0, 0, n) }

// DaysBetween returns the number of calendar days from a to b (b - a).
func DaysBetween(a, b Date) int {
	a = time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, loc)
	b = time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, loc)
	return int(b.Sub(a).Hours() / 24)
}

// IsLastDayOfMonth reports whether d is the final calendar day of its month.
func IsLastDayOfMonth(d Date) bool {
	return d.Day() == LastDayOfMonth(d.Year(), d.Month()).Day()
}

// LastDayOfMonth returns the last day of the given month.
func LastDayOfMonth(y int, m time.Month) Date {
	return New(y, m+1, 0)
}

// AddMonthClamped adds n months, clamping the day to the target month length
// (anchor based: Jan 31 + 1m -> Feb 28/29, +2m -> Mar 31).
//
// It deliberately does not use time.Time.AddDate: as of Go 1.27 AddDate
// normalises date components before adding, so Jan 31 + 1 month overflows to
// March 3. Month arithmetic here is performed on the first of the month and
// the anchor day is re-applied with an explicit clamp.
func AddMonthClamped(d Date, n int) Date {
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
	last := LastDayOfMonth(y, time.Month(m)).Day()
	day := d.Day()
	if day > last {
		day = last
	}
	return New(y, time.Month(m), day)
}

// AddMonthPreservingEOM adds n months: if the input is the last calendar day
// of its month, the result is forced to the last day of the target month;
// otherwise plain clamped month arithmetic on the same day applies.
func AddMonthPreservingEOM(d Date, n int) Date {
	if IsLastDayOfMonth(d) {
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
		return LastDayOfMonth(y, time.Month(m))
	}
	return AddMonthClamped(d, n)
}

// AddMonthTarget30 adds n months forcing the day to 30 when the target month
// is long enough, else its last day (used by the 30/360 month-end policy).
func AddMonthTarget30(d Date, n int) Date {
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
	lastDay := LastDayOfMonth(y, time.Month(m)).Day()
	day := 30
	if lastDay < 30 {
		day = lastDay
	}
	return New(y, time.Month(m), day)
}
