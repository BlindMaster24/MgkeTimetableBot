package utils

import (
	"testing"
	"time"
)

func TestWeekRangeMatchesTheWeekDayIndices(t *testing.T) {
	zones := []*time.Location{
		time.UTC,
		time.FixedZone("Europe/Minsk", 3*60*60),
		time.FixedZone("America/Chicago", -6*60*60),
		time.FixedZone("Pacific/Kiritimati", 14*60*60),
	}

	for _, zone := range zones {
		for _, isoWeek := range []int{2900, 2957, 2958, 3000} {
			week := WeekIndexFromNumber(isoWeek)

			first, last := week.WeekRange()
			if first.Weekday() != time.Monday || last.Weekday() != time.Sunday {
				t.Errorf("%s: week %d spans %s..%s, want Monday..Sunday", zone, isoWeek, first.Weekday(), last.Weekday())
			}

			minDay, maxDay := week.WeekDayIndexRange()
			if minDay != isoWeek*7 || maxDay != isoWeek*7+6 {
				t.Errorf("%s: week %d covers day indices %d..%d, want %d..%d", zone, isoWeek, minDay, maxDay, isoWeek*7, isoWeek*7+6)
			}

			if got := DayIndexFromDate(first); got != minDay {
				t.Errorf("%s: the first day of week %d has day index %d, want %d", zone, isoWeek, got, minDay)
			}
			if got := DayIndexFromDate(last); got != maxDay {
				t.Errorf("%s: the last day of week %d has day index %d, want %d", zone, isoWeek, got, maxDay)
			}
		}
	}
}

func TestWeekIndexRoundTripsThroughItsRange(t *testing.T) {
	zones := []*time.Location{
		time.UTC,
		time.FixedZone("Europe/Minsk", 3*60*60),
		time.FixedZone("America/Chicago", -6*60*60),
	}

	for _, zone := range zones {
		for _, day := range []time.Time{
			time.Date(2026, 9, 7, 8, 0, 0, 0, zone),
			time.Date(2026, 9, 14, 23, 30, 0, 0, zone),
			time.Date(2027, 1, 3, 12, 0, 0, 0, zone),
		} {
			week := WeekIndexFromDate(day)
			first, last := week.WeekRange()

			if day.Before(first) || day.After(last.AddDate(0, 0, 1)) {
				t.Errorf("%s: %s falls outside its own week %s..%s", zone, day.Format("02.01.2006"), first.Format("02.01.2006"), last.Format("02.01.2006"))
			}

			if got := WeekIndexFromDate(first).Value(); got != week.Value() {
				t.Errorf("%s: the first day of week %d maps back to week %d", zone, week.Value(), got)
			}
		}
	}
}

func TestAcademicWeekNumberRoundTrips(t *testing.T) {
	zones := []*time.Location{
		time.UTC,
		time.FixedZone("Europe/Minsk", 3*60*60),
	}

	for _, zone := range zones {
		today := time.Date(2026, 11, 18, 10, 0, 0, 0, zone)

		for _, week := range []int{WeekIndexFromDate(today).Value(), WeekIndexFromDate(today).Value() - 4, WeekIndexFromDate(today).Value() + 3} {
			source := WeekIndexFromNumber(week)
			academic := source.AcademicWeekNumber()

			if got := WeekIndexFromAcademicNumber(academic, today).Value(); got != week {
				t.Errorf("%s: academic week %d maps to week index %d, want %d", zone, academic, got, week)
			}
		}
	}
}

func TestAcademicWeekNumberStartsAtTheWeekHoldingSeptemberFirst(t *testing.T) {
	// 1 September 2026 is a Tuesday, so week 1 starts on Monday 31.08 and
	// the first September Monday already opens week 2.
	start := WeekIndexFromDate(time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC))
	if got := start.AcademicWeekNumber(); got != 1 {
		t.Errorf("the first academic week = %d, want 1", got)
	}

	second := WeekIndexFromNumber(start.Value() + 1)
	if got := second.AcademicWeekNumber(); got != 2 {
		t.Errorf("the second academic week = %d, want 2", got)
	}
}

func TestAcademicWeekNumberInEarlySeptember(t *testing.T) {
	cases := []struct {
		name      string
		day       time.Time
		want      int
		firstWeek time.Time
	}{
		// 1 September 2026 is a Tuesday: its week (from Monday 31.08) is
		// week 1 and the following Monday already starts week 2.
		{"september first on tuesday", time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), 1, time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)},
		{"monday after a tuesday start", time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC), 2, time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)},
		// 1 September 2023 is a Friday: week 1 starts on Monday 28.08.
		{"september first on friday", time.Date(2023, 9, 1, 0, 0, 0, 0, time.UTC), 1, time.Date(2023, 8, 28, 0, 0, 0, 0, time.UTC)},
		// 1 September 2024 is a Sunday: lessons start on Monday 02.09,
		// which is week 1; the week containing 01.09 is still the old year.
		{"monday after a sunday start", time.Date(2024, 9, 2, 0, 0, 0, 0, time.UTC), 1, time.Date(2024, 9, 2, 0, 0, 0, 0, time.UTC)},
		// 1 September 2025 is a Monday.
		{"september first on monday", time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC), 1, time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := WeekIndexFromDate(tc.day).AcademicWeekNumber(); got != tc.want {
				t.Errorf("%s: academic week = %d, want %d", tc.day.Format("02.01.2006"), got, tc.want)
			}
			if got := WeekIndexFromAcademicNumber(1, tc.day); got != WeekIndexFromDate(tc.firstWeek) {
				t.Errorf("%s: academic week 1 starts %s, want the week of %s",
					tc.day.Format("02.01.2006"), got.FirstDayDate().Format("02.01.2006"), tc.firstWeek.Format("02.01.2006"))
			}
		})
	}

	if got := WeekIndexFromDate(time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC)).AcademicWeekNumber(); got == 1 {
		t.Errorf("the Sunday week before a Sunday 1 September must not be week 1, got %d", got)
	}
}

// Mutation survivors (docs/mutation-testing.md): each test below pins a
// boundary a flipped operator or off-by-one used to pass unnoticed.

func TestAcademicYearStartingOnSundayStartsNextMonday(t *testing.T) {
	// 1 September 2024 was a Sunday, so academic week 1 starts Monday 2 Sep.
	first := WeekIndexFromAcademicNumber(1, time.Date(2024, 9, 15, 0, 0, 0, 0, time.UTC))
	if got := first.FirstDayDate(); got.Format("02.01.2006") != "02.09.2024" {
		t.Errorf("first academic week starts %s, want 02.09.2024", got.Format("02.01.2006"))
	}
	if got := first.AcademicWeekNumber(); got != 1 {
		t.Errorf("academic week number = %d, want 1", got)
	}
}

func TestNextAdvancesExactlyOneWeek(t *testing.T) {
	week := WeekIndexFromNumber(2958)
	if got := week.Next().Value(); got != 2959 {
		t.Errorf("Next() = %d, want 2959", got)
	}
	if got := week.Next().FirstDayDate().Sub(week.FirstDayDate()); got != 7*24*time.Hour {
		t.Errorf("Next() starts %v later, want 168h", got)
	}
}

func TestIsFutureWeekExcludesCurrentWeek(t *testing.T) {
	for {
		current := WeekIndexFromDate(SiteNow())
		if current.IsFutureWeek() {
			t.Error("the current week must not be a future week")
		}
		if !current.Next().IsFutureWeek() {
			// The week may have rolled over between the two reads; retry
			// once with a fresh current week instead of flaking.
			if WeekIndexFromDate(SiteNow()).Value() != current.Value() {
				continue
			}
			t.Error("next week must be a future week")
		}
		if WeekIndexFromNumber(current.Value() - 1).IsFutureWeek() {
			t.Error("last week must not be a future week")
		}
		return
	}
}
