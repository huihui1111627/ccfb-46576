package sim

import (
	"time"

	"interestrecon/internal/calendar"
	"interestrecon/internal/dates"
)

// Lunar New Year (Spring Festival) first holiday day, 2015-2030. This is a
// simulated table; real Chinese New Year dates are close but makeup-workday
// rules are intentionally omitted (irrelevant to the component).
var springFestival = map[int]string{
	2015: "2015-02-18",
	2016: "2016-02-07",
	2017: "2017-01-27",
	2018: "2018-02-15",
	2019: "2019-02-04",
	2020: "2020-01-24",
	2021: "2021-02-11",
	2022: "2022-01-31",
	2023: "2023-01-21",
	2024: "2024-02-09",
	2025: "2025-01-28",
	2026: "2026-02-16",
	2027: "2027-02-05",
	2028: "2028-01-25",
	2029: "2029-02-12",
	2030: "2030-02-02",
}

// BuildCNCalendar builds the simulated mainland-China calendar for years
// [fromYear, toYear]. Weekends are handled by the calendar itself.
//
// In addition to the standard statutory blocks (New Year, Spring Festival,
// Qingming, Labour Day, Dragon Boat, Mid-Autumn, National Day) it injects:
//   - one synthetic 9-day continuous holiday block (2024-10-01..09), so
//     long-holiday adjustment paths are always exercised;
//   - deterministic extra single-day holidays (synthetic bank closures)
//     generated from a fixed formula so the calendar is reproducible.
func BuildCNCalendar(fromYear, toYear int) *calendar.Calendar {
	hol := map[int]dates.Date{}
	add := func(s string) {
		d := dates.MustParse(s)
		hol[dates.Key(d)] = d
	}
	addRange := func(start string, n int) {
		d := dates.MustParse(start)
		for i := 0; i < n; i++ {
			hol[dates.Key(d)] = d
			d = dates.AddDays(d, 1)
		}
	}

	for y := fromYear; y <= toYear; y++ {
		// New Year: Jan 1-3.
		addRange(iso(y, 1, 1), 3)

		// Spring Festival: 7-day block starting at the table date.
		addRange(springFestival[y], 7)

		// Qingming (simulated fixed Apr 4-6).
		addRange(iso(y, 4, 4), 3)

		// Labour Day: May 1-5.
		addRange(iso(y, 5, 1), 5)

		// Dragon Boat: simulated fixed Jun 19-21.
		addRange(iso(y, 6, 19), 3)

		// Mid-Autumn: simulated fixed Sep 15-17.
		addRange(iso(y, 9, 15), 3)

		// National Day: Oct 1-7, except 2024 which carries the extra-long
		// synthetic 9-day block (through Oct 9, including a weekend).
		if y == 2024 {
			addRange(iso(y, 10, 1), 9)
		} else {
			addRange(iso(y, 10, 1), 7)
		}

		// Two deterministic synthetic single-day closures per year.
		add(iso(y, time.March, 6+seededMod(y, 2)))
		add(iso(y, time.November, 10+seededMod(y, 3)))
	}
	return calendar.New("CN-SIM", mapValues(hol))
}

func iso(y int, m time.Month, d int) string {
	return dates.New(y, m, d).Format("2006-01-02")
}

func seededMod(y, n int) int {
	// Deterministic pseudo offset without importing math/rand here.
	return ((y*1103515245 + 12345) >> 8) % n
}

func mapValues(m map[int]dates.Date) []dates.Date {
	out := make([]dates.Date, 0, len(m))
	for _, d := range m {
		out = append(out, d)
	}
	return out
}
