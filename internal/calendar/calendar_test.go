package calendar

import (
	"testing"

	"interestrecon/internal/dates"
)

// Synthetic 9-day continuous holiday block, with weekends inside, covering a
// month boundary: Sat 2024-09-28 .. Sun 2024-10-06.
func longBlockCalendar() *Calendar {
	var hol []dates.Date
	d := dates.MustParse("2024-09-28")
	for i := 0; i < 9; i++ {
		hol = append(hol, d)
		d = dates.AddDays(d, 1)
	}
	return New("TEST", hol)
}

func TestAdjustmentsLongBlock(t *testing.T) {
	cal := longBlockCalendar()
	// Friday 2024-09-27 is the last business day before the block.
	anchor := dates.MustParse("2024-09-27")
	if !cal.IsBusinessDay(anchor) {
		t.Fatal("Sep 27 should be business")
	}
	// A cash flow due Sep 30 (inside block) follows to Mon Oct 7.
	due := dates.MustParse("2024-09-30")
	got := cal.Adjust(due, BDCFollowing)
	if want := dates.MustParse("2024-10-07"); dates.Key(got) != dates.Key(want) {
		t.Fatalf("following = %s, want 2024-10-07", dates.Format(got))
	}
	// Preceding goes back to Sep 27.
	got = cal.Adjust(due, BDCPreceding)
	if want := dates.MustParse("2024-09-27"); dates.Key(got) != dates.Key(want) {
		t.Fatalf("preceding = %s, want 2024-09-27", dates.Format(got))
	}
	// Modified following: the following date (Oct 7) crosses months, so the
	// convention reverts to the preceding business day, Sep 27.
	got = cal.Adjust(due, BDCModifiedFollow)
	if want := dates.MustParse("2024-09-27"); dates.Key(got) != dates.Key(want) {
		t.Fatalf("mod following = %s, want 2024-09-27", dates.Format(got))
	}
}

func TestModifiedFollowingCrossMonth(t *testing.T) {
	cal := New("TEST", []dates.Date{
		dates.MustParse("2024-05-31"), // Friday end-of-month is a holiday
	})
	// May 31 -> following would be Jun 3; mod-following must revert to May 30.
	got := cal.Adjust(dates.MustParse("2024-05-31"), BDCModifiedFollow)
	want := dates.MustParse("2024-05-30")
	if dates.Key(got) != dates.Key(want) {
		t.Fatalf("mod-following cross-month = %s, want %s", dates.Format(got), dates.Format(want))
	}
}

func TestModifiedPrecedingCrossMonth(t *testing.T) {
	cal := New("TEST", []dates.Date{
		dates.MustParse("2024-06-03"), // Monday; Jun 1/2 are the weekend
	})
	// Jun 1 (Sat) -> preceding would be May 31 (Fri); mod-preceding reverts
	// forward to Jun 4.
	got := cal.Adjust(dates.MustParse("2024-06-01"), BDCModPreceding)
	want := dates.MustParse("2024-06-04")
	if dates.Key(got) != dates.Key(want) {
		t.Fatalf("mod-preceding = %s, want %s", dates.Format(got), dates.Format(want))
	}
}

func TestUnadjustedNeverMoves(t *testing.T) {
	cal := longBlockCalendar()
	due := dates.MustParse("2024-10-01")
	if got := cal.Adjust(due, BDCUnadjusted); dates.Key(got) != dates.Key(due) {
		t.Fatalf("unadjusted moved to %s", dates.Format(got))
	}
}
