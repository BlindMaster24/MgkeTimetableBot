package utils

import (
	"time"
)

var startingWeekIndexDate = time.Date(1970, 1, 5, 0, 0, 0, 0, time.UTC)

// SiteLocation is the time zone the timetable lives in. The bot's clock may
// run in UTC while the college lives in Minsk, so anything that turns "now"
// into a calendar day must use this location instead of time.Local.
var SiteLocation = loadSiteLocation()

// SiteNow is the current moment in SiteLocation.
func SiteNow() time.Time {
	return time.Now().In(SiteLocation)
}

func loadSiteLocation() *time.Location {
	if loc, err := time.LoadLocation("Europe/Minsk"); err == nil {
		return loc
	}
	return time.FixedZone("Europe/Minsk", 3*60*60)
}

func dayNumber(date time.Time) int64 {
	year, month, day := date.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).UnixMilli() / oneDayMs
}

const (
	oneDayMs  = 24 * 60 * 60 * 1000
	oneWeekMs = 7 * oneDayMs
)

type WeekIndex struct {
	value int
}

func WeekIndexFromDate(date time.Time) WeekIndex {
	year, month, dayOfMonth := date.Date()
	// A Monday-start index already keeps Sunday inside its own week (it is the
	// sixth day), so the weekday itself needs no adjustment.
	day := time.Date(year, month, dayOfMonth, 0, 0, 0, 0, time.UTC)
	days := dayNumber(day) - dayNumber(startingWeekIndexDate)
	return WeekIndex{value: int(days / 7)}
}

func WeekIndexFromNumber(n int) WeekIndex {
	return WeekIndex{value: n}
}

func WeekIndexFromAcademicNumber(weekNumber int, date time.Time) WeekIndex {
	start := academicYearStartDate(date)
	return WeekIndexFromDate(start.AddDate(0, 0, 7*(weekNumber-1)))
}

func (w WeekIndex) Value() int {
	return w.value
}

func (w WeekIndex) FirstDayDate() time.Time {
	return DayIndexToDate(w.value * 7)
}

func (w WeekIndex) WeekRange() (time.Time, time.Time) {
	d1 := w.FirstDayDate()
	d2 := d1.AddDate(0, 0, 6)
	return d1, d2
}

func (w WeekIndex) AcademicWeekNumber() int {
	d := w.FirstDayDate()
	weeks := dayNumber(d) - dayNumber(academicYearStartDate(d))
	return int(weeks/7) + 1
}

func (w WeekIndex) WeekDayIndexRange() (int, int) {
	d1, d2 := w.WeekRange()
	return DayIndexFromDate(d1), DayIndexFromDate(d2)
}

func (w WeekIndex) Next() WeekIndex {
	return WeekIndexFromNumber(w.value + 1)
}

func (w WeekIndex) IsFutureWeek() bool {
	return w.value > WeekIndexFromDate(SiteNow()).Value()
}

func (w WeekIndex) String() string {
	d1, d2 := w.WeekRange()
	return d1.Format("02.01") + "-" + d2.Format("02.01")
}

// academicYearStartDate is the Monday of academic week 1: the week holding
// 1 September when it falls on a weekday, otherwise the Monday after it, so
// lessons on 1-4 September are week 1 rather than the tail of the old year.
// That Monday can sit in late August, so the year is picked by comparing
// calendar days, not by the month alone.
func academicYearStartDate(date time.Time) time.Time {
	start := academicYearStart(date.Year())
	if dayNumber(date) < dayNumber(start) {
		start = academicYearStart(date.Year() - 1)
	}
	return start
}

func academicYearStart(year int) time.Time {
	sep1 := time.Date(year, 9, 1, 0, 0, 0, 0, time.UTC)
	switch day := sep1.Weekday(); day {
	case time.Saturday:
		return sep1.AddDate(0, 0, 2)
	case time.Sunday:
		return sep1.AddDate(0, 0, 1)
	default:
		return sep1.AddDate(0, 0, 1-int(day))
	}
}

func DayIndexFromDate(date time.Time) int {
	return int(dayNumber(date) - dayNumber(startingWeekIndexDate))
}

func DayIndexToDate(index int) time.Time {
	return time.UnixMilli((dayNumber(startingWeekIndexDate) + int64(index)) * oneDayMs).UTC()
}
