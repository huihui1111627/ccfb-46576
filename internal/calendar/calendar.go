// Package calendar provides holiday calendars and business-day adjustment
// conventions. The simulated systems use a mainland-China style calendar with
// weekends and holiday blocks; synthetic extra holidays let the tests build
// long continuous holiday stretches.
package calendar

import (
	"sort"

	"interestrecon/internal/dates"
)

// BusinessDayConvention controls how a non-business date is adjusted.
type BusinessDayConvention string

// Supported business-day conventions.
const (
	BDCUnadjusted     BusinessDayConvention = "UNADJUSTED"    // keep the calendar date
	BDCFollowing      BusinessDayConvention = "FOLLOWING"     // next business day
	BDCModifiedFollow BusinessDayConvention = "MOD_FOLLOWING" // next business day, unless it crosses months: then previous
	BDCPreceding      BusinessDayConvention = "PRECEDING"     // previous business day
	BDCModPreceding   BusinessDayConvention = "MOD_PRECEDING" // previous business day, unless it crosses months: then next
)

// AllBDC lists every supported business-day convention.
func AllBDC() []BusinessDayConvention {
	return []BusinessDayConvention{BDCUnadjusted, BDCFollowing, BDCModifiedFollow, BDCPreceding, BDCModPreceding}
}

// Valid reports whether b is supported.
func (b BusinessDayConvention) Valid() bool {
	for _, x := range AllBDC() {
		if x == b {
			return true
		}
	}
	return false
}

// Calendar is an immutable set of non-business dates (holidays plus weekends).
type Calendar struct {
	name     string
	holidays map[int]dates.Date // keyed by dates.Key
}

// New builds a calendar from a holiday list; weekends are always non-business.
func New(name string, holidays []dates.Date) *Calendar {
	m := make(map[int]dates.Date, len(holidays))
	for _, h := range holidays {
		m[dates.Key(h)] = h
	}
	return &Calendar{name: name, holidays: m}
}

// Name returns the calendar name.
func (c *Calendar) Name() string { return c.name }

// IsWeekend reports whether d falls on Saturday or Sunday.
func IsWeekend(d dates.Date) bool {
	w := d.Weekday()
	return w == 6 || w == 0
}

// IsBusinessDay reports whether d is neither a weekend nor a holiday.
func (c *Calendar) IsBusinessDay(d dates.Date) bool {
	if IsWeekend(d) {
		return false
	}
	_, off := c.holidays[dates.Key(d)]
	return !off
}

// IsHoliday reports whether d is explicitly listed as a holiday (weekends
// excluded).
func (c *Calendar) IsHoliday(d dates.Date) bool {
	_, off := c.holidays[dates.Key(d)]
	return off
}

// Holidays returns the sorted holiday list.
func (c *Calendar) Holidays() []dates.Date {
	out := make([]dates.Date, 0, len(c.holidays))
	for _, d := range c.holidays {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return dates.Key(out[i]) < dates.Key(out[j]) })
	return out
}

// Adjust moves d according to the business-day convention.
func (c *Calendar) Adjust(d dates.Date, bdc BusinessDayConvention) dates.Date {
	switch bdc {
	case BDCUnadjusted:
		return d
	case BDCFollowing:
		return c.nextBusiness(d)
	case BDCModifiedFollow:
		n := c.nextBusiness(d)
		if n.Month() != d.Month() {
			return c.prevBusiness(d)
		}
		return n
	case BDCPreceding:
		return c.prevBusiness(d)
	case BDCModPreceding:
		p := c.prevBusiness(d)
		if p.Month() != d.Month() {
			return c.nextBusiness(d)
		}
		return p
	default:
		panic("unknown business-day convention: " + bdc)
	}
}

func (c *Calendar) nextBusiness(d dates.Date) dates.Date {
	for !c.IsBusinessDay(d) {
		d = dates.AddDays(d, 1)
	}
	return d
}

func (c *Calendar) prevBusiness(d dates.Date) dates.Date {
	for !c.IsBusinessDay(d) {
		d = dates.AddDays(d, -1)
	}
	return d
}
