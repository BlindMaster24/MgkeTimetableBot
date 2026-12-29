package telegram

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/blindmaster24/MgkeTimetableBot/internal/cache"
	"github.com/blindmaster24/MgkeTimetableBot/internal/utils"
)

func TestNowTimeUsesTheSiteLocation(t *testing.T) {
	b := &Bot{}
	if got := b.nowTime().Location(); got != utils.SiteLocation {
		t.Fatalf("nowTime location = %v, want the site location %v", got, utils.SiteLocation)
	}
}

func TestRelevantWeekOnSundayDoesNotFallBackToThePublishedCurrentWeek(t *testing.T) {
	caller := &capturingCaller{}
	b, _ := setupE2EBotWithCaller(t, caller, 777)

	sunday := time.Date(2026, 9, 13, 12, 0, 0, 0, utils.SiteLocation)
	if sunday.Weekday() != time.Sunday {
		t.Fatalf("fixture drift: %v is not a Sunday", sunday)
	}
	b.SetNow(func() time.Time { return sunday })
	cur := utils.WeekIndexFromDate(sunday).Value()

	// The current week is published, the next one is not yet: Sunday already
	// belongs to the coming week, so there is nothing to fall back from.
	b.cache.Groups = &cache.RaspEntry[cache.GroupTimetable]{LastWeekIndex: cur}
	b.cache.Teachers = &cache.RaspEntry[cache.TeacherTimetable]{LastWeekIndex: cur}
	if got := b.relevantWeekIndex().Value(); got != cur+1 {
		t.Fatalf("Sunday with the current week published: relevant = %d, want next week %d", got, cur+1)
	}

	// Neither table reached the current week: fall back to the newest
	// published week, Sunday or not.
	b.cache.Groups = &cache.RaspEntry[cache.GroupTimetable]{LastWeekIndex: cur - 1}
	b.cache.Teachers = &cache.RaspEntry[cache.TeacherTimetable]{LastWeekIndex: cur - 2}
	if got := b.relevantWeekIndex().Value(); got != cur-1 {
		t.Fatalf("Sunday with nothing current published: relevant = %d, want %d", got, cur-1)
	}
}

func TestWeekCallbacksRejectWeekIndexesOutsideTheBounds(t *testing.T) {
	t.Chdir(t.TempDir())
	caller := &capturingCaller{}
	bot, _ := setupE2EBotWithCaller(t, caller, 777)

	moment := time.Date(2026, 9, 16, 12, 0, 0, 0, utils.SiteLocation)
	bot.SetNow(func() time.Time { return moment })
	far := utils.WeekIndexFromNumber(utils.WeekIndexFromDate(moment).Value() + 52)
	seedWeek(bot, far)

	chat, err := bot.chatRepo.FindOrCreate("telegram", 777)
	if err != nil {
		t.Fatal(err)
	}
	data := "timetable_g:167:" + strconv.Itoa(far.Value()) + ":0:1"
	u := &Update{UserID: 777, ChatID: 777, Bot: bot, Data: data}
	u.Callback = callbackFor(777)
	if err := bot.handleTimetableCb(context.Background(), u, chat, "group", data); err != nil {
		t.Fatal(err)
	}
	if text := caller.last(); !strings.Contains(text, bot.loc("no_timetable")) || strings.Contains(text, "Предмет") {
		t.Fatalf("a forged week index must not render that week, got:\n%s", text)
	}

	toast, err := bot.handleImagePayload(context.Background(), u, "g", "167:"+strconv.Itoa(far.Value()))
	if err != nil {
		t.Fatal(err)
	}
	if toast != bot.loc("no_timetable") {
		t.Fatalf("image callback toast = %q, want %q", toast, bot.loc("no_timetable"))
	}
}

func TestBuildWeekLabelCoversTheWholeMondayToSundayWeek(t *testing.T) {
	b, _, _ := setupTestBotWithData(t)
	days := []map[string]any{
		{"day": "01.09.2026"},
		{"day": "05.09.2026"},
	}
	label := b.buildWeekLabel(days)
	for _, want := range []string{"№1", "31.08.2026", "06.09.2026"} {
		if !strings.Contains(label, want) {
			t.Errorf("week label %q must contain %q", label, want)
		}
	}
}
