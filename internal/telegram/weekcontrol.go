package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/blindmaster24/MgkeTimetableBot/internal/utils"
	"github.com/mymmrac/telego"
)

func (b *Bot) weekControlKeyboard(ctx context.Context, typeName, value string, weekIndex int, hidePastDays bool) *telego.InlineKeyboardMarkup {
	return b.weekControlKeyboardHeader(ctx, typeName, value, weekIndex, hidePastDays, false)
}

func (b *Bot) weekControlKeyboardHeader(ctx context.Context, typeName, value string, weekIndex int, hidePastDays bool, showHeader bool) *telego.InlineKeyboardMarkup {
	minWeek, maxWeek := b.weekIndexBounds(ctx)
	currentWeek := utils.WeekIndexFromDate(b.nowTime()).Value()

	typeLetter := string(typeName[0])

	keyboard := &telego.InlineKeyboardMarkup{
		InlineKeyboard: make([][]telego.InlineKeyboardButton, 0),
	}

	var navRow []telego.InlineKeyboardButton

	if weekIndex-1 >= minWeek {
		navRow = append(navRow, telego.InlineKeyboardButton{
			Text:         "⬅️",
			CallbackData: fmt.Sprintf("timetable_%s:%s:%d:%s:%s", typeLetter, value, weekIndex-1, payloadFlag(hidePastDays), payloadFlag(showHeader)),
		})
	}

	if hidePastDays && weekIndex == currentWeek {
		navRow = append(navRow, telego.InlineKeyboardButton{
			Text:         "🔼",
			CallbackData: fmt.Sprintf("timetable_%s:%s:%d:a:%s", typeLetter, value, weekIndex, payloadFlag(showHeader)),
		})
	}

	if weekIndex+1 <= maxWeek {
		navRow = append(navRow, telego.InlineKeyboardButton{
			Text:         "➡️",
			CallbackData: fmt.Sprintf("timetable_%s:%s:%d:%s:%s", typeLetter, value, weekIndex+1, payloadFlag(hidePastDays), payloadFlag(showHeader)),
		})
	}

	if len(navRow) > 0 {
		keyboard.InlineKeyboard = append(keyboard.InlineKeyboard, navRow)
	}

	keyboard.InlineKeyboard = append(keyboard.InlineKeyboard, []telego.InlineKeyboardButton{
		{
			Text:         b.loc("week_image_button"),
			CallbackData: fmt.Sprintf("image_%s:%s:%d", typeLetter, value, weekIndex),
		},
	})

	return keyboard
}

func (b *Bot) weekIndexBounds(ctx context.Context) (int, int) {
	minWeek, maxWeek := 0, 0
	if b.archive != nil {
		if bounds, err := b.archive.WeekIndexBounds(ctx); err == nil && bounds.Max > 0 {
			minWeek, maxWeek = int(bounds.Min), int(bounds.Max)
		}
	}
	if maxWeek == 0 {
		current := utils.WeekIndexFromDate(b.nowTime()).Value()
		minWeek, maxWeek = current-1, current+2
	}
	// The week the bot itself offers must stay reachable even when the
	// published table lags behind the archive (or runs ahead of it).
	if relevant := b.relevantWeekIndex().Value(); relevant < minWeek {
		minWeek = relevant
	} else if relevant > maxWeek {
		maxWeek = relevant
	}
	return minWeek, maxWeek
}

// weekIndexInBounds reports whether a callback-supplied week index is one
// the bot could have offered; forged payloads must not render arbitrary
// weeks (or overflow the day-index math).
func (b *Bot) weekIndexInBounds(ctx context.Context, weekIndex int) bool {
	minWeek, maxWeek := b.weekIndexBounds(ctx)
	return weekIndex >= minWeek && weekIndex <= maxWeek
}

func (b *Bot) relevantWeekIndex() utils.WeekIndex {
	date := b.nowTime()
	current := utils.WeekIndexFromDate(date).Value()
	relevant := current
	if date.Weekday() == time.Sunday {
		relevant++
	}
	// Fall back only when neither table reached the current week: a teacher
	// table that lags a week behind must not drag every group back to it,
	// and on Sunday a published current week must not pull the view back
	// from the coming week just because that one is not published yet.
	published := 0
	if b.cache != nil {
		if b.cache.Groups != nil && b.cache.Groups.LastWeekIndex > published {
			published = b.cache.Groups.LastWeekIndex
		}
		if b.cache.Teachers != nil && b.cache.Teachers.LastWeekIndex > published {
			published = b.cache.Teachers.LastWeekIndex
		}
	}
	if published > 0 && published < current {
		relevant = published
	}
	return utils.WeekIndexFromNumber(relevant)
}

type timetableGroupCb struct{ bot *Bot }

func (cb *timetableGroupCb) Prefix() string { return "timetable_g:" }
func (cb *timetableGroupCb) Handler(ctx context.Context, u *Update) error {
	cb.bot.AnswerCallback(u.Callback.ID, "")
	chat, err := cb.bot.chatRepo.FindOrCreate("telegram", u.UserID)
	if err != nil {
		return u.Bot.SendText(u.ChatID, cb.bot.loc("data_not_loaded"))
	}
	return cb.bot.handleTimetableCb(ctx, u, chat, "group", u.Data)
}

type timetableTeacherCb struct{ bot *Bot }

func (cb *timetableTeacherCb) Prefix() string { return "timetable_t:" }
func (cb *timetableTeacherCb) Handler(ctx context.Context, u *Update) error {
	cb.bot.AnswerCallback(u.Callback.ID, "")
	chat, err := cb.bot.chatRepo.FindOrCreate("telegram", u.UserID)
	if err != nil {
		return u.Bot.SendText(u.ChatID, cb.bot.loc("data_not_loaded"))
	}
	return cb.bot.handleTimetableCb(ctx, u, chat, "teacher", u.Data)
}

func (b *Bot) handleTimetableCb(ctx context.Context, u *Update, chat *Chat, typeName, data string) error {
	payload := strings.TrimPrefix(data, "timetable_"+string(typeName[0])+":")

	type timetablePayload struct {
		Value        string
		WeekIndex    int
		HidePastDays bool
		ShowHeader   bool
	}

	var p timetablePayload
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		parts := strings.SplitN(payload, ":", 4)
		if len(parts) >= 1 {
			p.Value = parts[0]
		}
		if len(parts) >= 2 {
			fmt.Sscanf(parts[1], "%d", &p.WeekIndex)
		}
		// The chat setting decides; "a" is the explicit "show the whole week"
		// button. Older payloads carry 1/0 snapshots, so a stale "0" no longer
		// reopens the past days after the operator turned hiding on.
		p.HidePastDays = chat.HidePastDays
		if len(parts) >= 3 && parts[2] == "a" {
			p.HidePastDays = false
		}
		if len(parts) >= 4 {
			p.ShowHeader = parts[3] == "1" || parts[3] == "true"
		} else {
			p.ShowHeader = true
		}
	}

	if p.WeekIndex == 0 {
		p.WeekIndex = b.relevantWeekIndex().Value()
	}

	week := utils.WeekIndexFromNumber(p.WeekIndex)

	if !b.hasCachedValue(typeName, p.Value) {
		if typeName == "teacher" {
			return b.sendOrEdit(u, b.loc("teacher_not_exists"), nil)
		}
		return b.sendOrEdit(u, b.loc("group_not_exists"), nil)
	}
	if !b.weekIndexInBounds(ctx, p.WeekIndex) {
		return b.sendOrEdit(u, b.loc("no_timetable"), nil)
	}

	days := b.weekDays(ctx, daysFromArchive, typeName, p.Value, week)
	if p.HidePastDays && p.WeekIndex == b.relevantWeekIndex().Value() {
		days = b.removePastDays(days)
	}

	opts := b.fmtOpts(chat, p.ShowHeader)
	opts.WeekLabel = b.buildWeekLabelFromWeek(week)

	text := b.formatDays(chat, typeName, p.Value, days, opts)
	if text == "" {
		text = b.loc("no_timetable")
	}

	kb := b.weekControlKeyboardHeader(ctx, typeName, p.Value, p.WeekIndex, p.HidePastDays, p.ShowHeader)
	return b.sendOrEdit(u, text, kb)
}

func (b *Bot) showWeekSchedule(ctx context.Context, u *Update, chat *Chat) error {
	target, ok := scheduleTargetFor(chat)
	if !ok {
		return u.Bot.SendText(u.ChatID, b.loc("need_group"))
	}

	if target.value == "" {
		hint := randomKey(target.hintMap(b))
		return u.Bot.SendText(u.ChatID, b.locData(target.notSelectedKey, map[string]interface{}{target.hintField: hint}))
	}

	if !b.hasCachedValue(target.typeName, target.value) {
		return u.Bot.SendText(u.ChatID, b.loc(target.notExistsKey))
	}

	week := b.relevantWeekIndex()
	days := b.weekDays(ctx, daysFromCache, target.typeName, target.value, week)
	allDays := days
	if chat.HidePastDays {
		days = b.removePastDays(days)
		if target.rolloverWhenPastHidden && len(days) == 0 && len(allDays) > 0 {
			week = utils.WeekIndexFromNumber(week.Value() + 1)
			days = b.weekDays(ctx, daysFromCache, target.typeName, target.value, week)
		}
	}

	opts := b.fmtOpts(chat, false)
	opts.WeekLabel = b.buildWeekLabelFromWeek(week)
	text := b.formatDays(chat, target.typeName, target.value, days, opts)
	if text == "" {
		return u.Bot.SendText(u.ChatID, b.loc("no_timetable"))
	}

	kb := b.weekControlKeyboard(ctx, target.typeName, target.value, week.Value(), chat.HidePastDays)
	return b.sendScheduleText(u, chat, text, kb)
}

func (b *Bot) buildWeekLabelFromWeek(week utils.WeekIndex) string {
	d1, d2 := week.WeekRange()
	weekNum := week.AcademicWeekNumber()
	return b.locData("week_label", map[string]interface{}{
		"Week":  weekNum,
		"Start": d1.Format("02.01.2006"),
		"End":   d2.Format("02.01.2006"),
	})
}

func (b *Bot) buildWeekLabel(days []map[string]any) string {
	if len(days) == 0 {
		return ""
	}

	firstDay, _ := days[0]["day"].(string)

	t1, err := time.Parse("02.01.2006", firstDay)
	if err != nil {
		return ""
	}

	// The label names the whole Monday..Sunday week, not the span of the
	// days that happen to be present (a partial or past-hidden week).
	return b.buildWeekLabelFromWeek(utils.WeekIndexFromDate(t1))
}

func extractWeekTypeAndValue(data string) (string, string) {
	parts := strings.SplitN(data, ":", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", ""
}
