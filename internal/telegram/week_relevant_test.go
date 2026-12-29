package telegram

import (
	"testing"
	"time"

	"github.com/blindmaster24/MgkeTimetableBot/internal/cache"
	"github.com/blindmaster24/MgkeTimetableBot/internal/utils"
)

func TestRelevantWeekIgnoresALaggingTeacherTable(t *testing.T) {
	caller := &capturingCaller{}
	b, _ := setupE2EBotWithCaller(t, caller, 777)

	wednesday := time.Date(2026, 9, 16, 12, 0, 0, 0, utils.SiteLocation)
	b.SetNow(func() time.Time { return wednesday })
	cur := utils.WeekIndexFromDate(wednesday).Value()
	b.cache.Groups = &cache.RaspEntry[cache.GroupTimetable]{LastWeekIndex: cur}
	b.cache.Teachers = &cache.RaspEntry[cache.TeacherTimetable]{LastWeekIndex: cur - 1}

	if got := b.relevantWeekIndex().Value(); got != cur {
		t.Fatalf("a teacher table one week behind dragged the week to %d, want %d", got, cur)
	}
}

func TestRelevantWeekFallsBackWhenNothingIsPublished(t *testing.T) {
	caller := &capturingCaller{}
	b, _ := setupE2EBotWithCaller(t, caller, 777)

	wednesday := time.Date(2026, 9, 16, 12, 0, 0, 0, utils.SiteLocation)
	b.SetNow(func() time.Time { return wednesday })
	cur := utils.WeekIndexFromDate(wednesday).Value()
	b.cache.Groups = &cache.RaspEntry[cache.GroupTimetable]{LastWeekIndex: cur - 2}
	b.cache.Teachers = &cache.RaspEntry[cache.TeacherTimetable]{LastWeekIndex: cur - 1}

	if got := b.relevantWeekIndex().Value(); got != cur-1 {
		t.Fatalf("the newest published week must win, got %d, want %d", got, cur-1)
	}
}
