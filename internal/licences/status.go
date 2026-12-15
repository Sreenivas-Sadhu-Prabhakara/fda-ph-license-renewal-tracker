package licences

import (
	"fmt"
	"sort"
	"time"
)

// Level is how close one licence is to lapsing, or how far past it. The live
// levels escalate: a licence crosses ok, then the ninety-day window, then
// sixty, then thirty, then lapsed, and it never goes back without a new
// licence in hand.
type Level string

const (
	// LevelPerpetual is a registration that does not lapse — a corporation
	// with perpetual existence under section 11 of the Revised Corporation
	// Code. It is on the dashboard so the operator can see it is there, not
	// because it needs watching.
	LevelPerpetual Level = "perpetual"
	// LevelUnknown is a licence with no expiry date recorded. It is NOT safe
	// to call it valid, so it reads amber and says plainly that nobody typed
	// the date in. An empty field must never read as all clear.
	LevelUnknown Level = "unknown"
	LevelOK      Level = "ok"
	LevelNotice  Level = "notice"
	LevelWarn    Level = "warn"
	LevelUrgent  Level = "urgent"
	// LevelLapsed is a licence whose expiry date has gone by. It is never
	// shown as nought days left: a lapsed licence reads lapsed, with how long
	// it has been lapsed for.
	LevelLapsed Level = "lapsed"
)

// Windows are the renewal alert thresholds in days before expiry — ninety,
// sixty and thirty by default, and whatever the operator sets after that.
type Windows struct {
	NoticeDays int `json:"noticeDays"`
	WarnDays   int `json:"warnDays"`
	UrgentDays int `json:"urgentDays"`
}

// DefaultWindows is 90, 60 and 30 days.
func DefaultWindows() Windows {
	return Windows{NoticeDays: DefaultNoticeDays, WarnDays: DefaultWarnDays, UrgentDays: DefaultUrgentDays}
}

// Validate rejects a set of windows that cannot mean anything.
func (w Windows) Validate() error {
	for _, n := range []struct {
		label string
		days  int
	}{
		{"first alert", w.NoticeDays},
		{"second alert", w.WarnDays},
		{"final alert", w.UrgentDays},
	} {
		if n.days < 0 {
			return fmt.Errorf("the %s cannot be a negative number of days", n.label)
		}
		if n.days > MaxWindowDays {
			return fmt.Errorf("the %s at %d days is further ahead than this tool will look (%d days)", n.label, n.days, MaxWindowDays)
		}
	}
	return nil
}

// Normalise sorts the three windows so the earliest alert is always the widest.
// An operator who types 30, 60, 90 into the three boxes in the order they read
// them meant the same thing as 90, 60, 30, and a dashboard that silently never
// fired an alert because of it would be the worst kind of bug in this tool.
func (w Windows) Normalise() Windows {
	days := []int{w.NoticeDays, w.WarnDays, w.UrgentDays}
	for i := range days {
		if days[i] < 0 {
			days[i] = 0
		}
		if days[i] > MaxWindowDays {
			days[i] = MaxWindowDays
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(days)))
	return Windows{NoticeDays: days[0], WarnDays: days[1], UrgentDays: days[2]}
}

// Days lists the windows from widest to narrowest, for the interface to print.
func (w Windows) Days() []int {
	n := w.Normalise()
	return []int{n.NoticeDays, n.WarnDays, n.UrgentDays}
}

// Status is the whole verdict on one licence as of one day: where it stands,
// which day the renewal actually has to be lodged by once the offices'
// closed days are taken into account, and — always — the rule each statement
// came from.
type Status struct {
	Level Level `json:"level"`

	// ExpiresOn is the date on the licence, untouched. A closed office never
	// moves it; it only moves the day you can act.
	ExpiresOn Date `json:"expiresOn"`

	// DaysLeft is whole days from asOf to the expiry: nought on the expiry day
	// itself, negative once it has gone by. Read DaysLapsed instead for a
	// lapsed licence — a lapsed licence is never reported as nought days left.
	DaysLeft int `json:"daysLeft"`
	// DaysLapsed is how long a lapsed licence has been lapsed for, in whole
	// days, and nought for anything not lapsed.
	DaysLapsed int  `json:"daysLapsed"`
	Lapsed     bool `json:"lapsed"`

	// WindowDays is the alert window that fired, or nought if none did.
	WindowDays int `json:"windowDays"`
	// WindowOpensOn is the day the first alert window opens — the day to start.
	WindowOpensOn Date `json:"windowOpensOn"`

	// LodgeBy is the day the renewal has to be lodged, after the non-working
	// day calendar has had its say. It carries the date before the move as
	// well, and why it moved.
	LodgeBy ActionDay `json:"lodgeBy"`
	// WorkingDaysToLodge counts the days the offices are actually open between
	// asOf and LodgeBy, inclusive. Nought once the day has gone by.
	WorkingDaysToLodge int `json:"workingDaysToLodge"`

	// RenewalFiled says a renewal has been lodged and not yet granted. It
	// never improves the level: a lodged application is not a licence.
	RenewalFiled bool `json:"renewalFiled"`
	FiledOn      Date `json:"filedOn"`

	// Draft marks a row the tool will not stand behind, because it relies on a
	// figure the tool could not source and the operator has not confirmed.
	// Every output built from a draft row is stamped DRAFT.
	Draft    bool     `json:"draft"`
	DraftWhy []string `json:"draftWhy"`

	Label  string `json:"label"`
	Colour string `json:"colour"`
	// Action is the one thing to do about this licence today.
	Action string `json:"action"`
	// Explain is the rule behind every statement above, in the order the
	// screen prints them. A verdict without its rule is not a verdict this
	// tool will give.
	Explain []string `json:"explain"`
}

// StatusOf is the whole alert rule, and the only place it is written.
//
// A licence is valid through the whole of its expiry date — one that says
// "valid until 31 December" is good on the 31st — so the expiry day itself is
// nought days left and inside the final alert window, not lapsed. It becomes
// lapsed on the following day.
//
// The windows are inclusive at their boundary: with the default windows,
// ninety days left is the first alert, sixty is the second and not the first,
// and thirty is the final one and not the second.
func StatusOf(l Licence, asOf Date, w Windows, cal Calendar, rule ClosedDayRule) Status {
	out := Status{
		ExpiresOn: l.ExpiresOn,
		Explain:   []string{},
		DraftWhy:  []string{},
	}
	out.DraftWhy = l.unverifiedFigures()
	out.Draft = !l.Confirmed && len(out.DraftWhy) > 0

	if l.Filing != nil && !l.Filing.FiledOn.Zero() {
		out.RenewalFiled = true
		out.FiledOn = l.Filing.FiledOn
	}

	if l.Cadence == Perpetual {
		out.Level = LevelPerpetual
		out.Label = "does not expire"
		out.Colour = "grey"
		out.Action = "nothing expires here — the reportorial filings this registration owes are not expiry dates and this tool does not track them"
		out.Explain = append(out.Explain, l.CadenceNote())
		out.finishDraft(l)
		return out
	}

	if l.ExpiresOn.Zero() {
		out.Level = LevelUnknown
		out.Label = "no expiry date recorded"
		out.Colour = "amber"
		out.Action = "enter the date printed on the licence — until then this tool cannot tell you whether it is current, and does not pretend to"
		out.Explain = append(out.Explain,
			"This row has no expiry date. That is not the same as being in order: a blank date is reported as unknown and never as valid.")
		out.finishDraft(l)
		return out
	}

	windows := w.Normalise()
	left := DaysBetween(asOf, l.ExpiresOn)
	out.DaysLeft = left
	out.WindowOpensOn = AddDays(l.ExpiresOn, -windows.NoticeDays)
	out.LodgeBy = l.LodgeBy(cal, rule)
	out.WorkingDaysToLodge = cal.WorkingDaysBetween(asOf, out.LodgeBy.On)

	switch {
	case left < 0:
		out.Level = LevelLapsed
		out.Lapsed = true
		out.DaysLapsed = -left
		// A lapsed licence is never "0 days left". It reads lapsed, and says
		// since when.
		out.DaysLeft = left
		out.Label = fmt.Sprintf("LAPSED — expired %s, %s ago", l.ExpiresOn, plural(-left, "day", "days"))
		out.Colour = "red"
	case left <= windows.UrgentDays:
		out.Level = LevelUrgent
		out.WindowDays = windows.UrgentDays
		out.Label = leftLabel(left)
		out.Colour = "red"
	case left <= windows.WarnDays:
		out.Level = LevelWarn
		out.WindowDays = windows.WarnDays
		out.Label = leftLabel(left)
		out.Colour = "amber"
	case left <= windows.NoticeDays:
		out.Level = LevelNotice
		out.WindowDays = windows.NoticeDays
		out.Label = leftLabel(left)
		out.Colour = "amber"
	default:
		out.Level = LevelOK
		out.Label = leftLabel(left)
		out.Colour = "green"
	}

	out.Explain = append(out.Explain, fmt.Sprintf(
		"Valid through the whole of %s, so the expiry day itself reads nought days left and the day after it reads lapsed.", l.ExpiresOn))
	out.Explain = append(out.Explain, fmt.Sprintf(
		"Alert windows: %d, %d and %d days before expiry. These are this tool's own convention and no authority requires them — change them in Settings.",
		windows.NoticeDays, windows.WarnDays, windows.UrgentDays))
	out.Explain = append(out.Explain, l.CadenceNote())
	if l.DeadlineNote() != "" {
		out.Explain = append(out.Explain, l.DeadlineNote())
	}
	if out.LodgeBy.Moved || out.LodgeBy.Why != "" {
		out.Explain = append(out.Explain, out.LodgeBy.Why+
			". The expiry date on the licence has not moved — only the day you can get to a counter.")
	}

	out.Action = actionFor(out, l, asOf)

	if out.RenewalFiled {
		out.Label += fmt.Sprintf(" · renewal lodged %s, not yet granted", l.Filing.FiledOn)
		out.Explain = append(out.Explain, fmt.Sprintf(
			"A renewal was lodged on %s%s and has not been granted. Lodging does not by itself extend a licence: whether you may keep operating on a lodged application is for %s to say, and this tool does not decide it. The row stays at whatever its expiry date makes it.",
			l.Filing.FiledOn, referenceSuffix(l.Filing.Reference), l.Authority.Label()))
	}

	out.finishDraft(l)
	return out
}

// finishDraft appends the draft explanation last, so it is the final thing read
// on a row the tool will not stand behind.
func (s *Status) finishDraft(l Licence) {
	if !s.Draft {
		return
	}
	s.Label = "DRAFT · " + s.Label
	s.Explain = append(s.Explain, fmt.Sprintf(
		"DRAFT: this row relies on %s that this tool could not source. Check %s against %s, then tick \"I have confirmed these figures\" on the licence. Until you do, every reminder prepared from this row is stamped DRAFT and the row is not counted as ready to file.",
		plural(len(s.DraftWhy), "a figure", "figures"), joinList(s.DraftWhy), l.Authority.Label()))
}

func actionFor(s Status, l Licence, asOf Date) string {
	if s.RenewalFiled {
		if s.Lapsed {
			return fmt.Sprintf("chase %s for the renewal lodged on %s — the old licence lapsed on %s and a lodged application is not a licence",
				l.Authority.Label(), l.Filing.FiledOn, AddDays(l.ExpiresOn, 1))
		}
		return fmt.Sprintf("chase %s for the renewal lodged on %s, and record the new licence the day it is granted",
			l.Authority.Label(), l.Filing.FiledOn)
	}
	switch s.Level {
	case LevelLapsed:
		return fmt.Sprintf("lapsed on %s — stop and deal with this one first, and ask %s what a late renewal needs",
			AddDays(l.ExpiresOn, 1), l.Authority.Label())
	case LevelUrgent, LevelWarn:
		if s.LodgeBy.On.Before(asOf) {
			return fmt.Sprintf("the day to lodge by (%s) has gone — lodge it now and ask %s what that costs you",
				s.LodgeBy.On, l.Authority.Label())
		}
		return fmt.Sprintf("lodge the renewal by %s — %s the offices are open",
			s.LodgeBy.On, plural(s.WorkingDaysToLodge, "day", "days"))
	case LevelNotice:
		return fmt.Sprintf("start gathering the renewal papers — lodge by %s", s.LodgeBy.On)
	case LevelOK:
		return fmt.Sprintf("nothing yet — the first alert window opens on %s", s.WindowOpensOn)
	default:
		return ""
	}
}

func referenceSuffix(ref string) string {
	if ref == "" {
		return " (no reference number recorded)"
	}
	return " under reference " + ref
}

func joinList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		out := ""
		for i, item := range items[:len(items)-1] {
			if i > 0 {
				out += ", "
			}
			out += item
		}
		return out + " and " + items[len(items)-1]
	}
}

func leftLabel(days int) string {
	if days == 0 {
		return "expires today — valid through the whole of today"
	}
	return plural(days, "day", "days") + " left"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// NeedsAction reports whether a status is one the operator has to do something
// about: anything from the first alert window onwards, a lapsed licence, and a
// licence whose expiry nobody recorded.
func (s Status) NeedsAction() bool {
	switch s.Level {
	case LevelNotice, LevelWarn, LevelUrgent, LevelLapsed, LevelUnknown:
		return true
	default:
		return false
	}
}

// rank orders the dashboard: the worst thing first.
func (s Status) rank() int {
	switch s.Level {
	case LevelLapsed:
		return 0
	case LevelUrgent:
		return 1
	case LevelWarn:
		return 2
	case LevelUnknown:
		return 3
	case LevelNotice:
		return 4
	case LevelOK:
		return 5
	case LevelPerpetual:
		return 6
	default:
		return 7
	}
}

// Counts summarises a dashboard for the strip of figures above it.
type Counts struct {
	Lapsed    int `json:"lapsed"`
	Urgent    int `json:"urgent"`
	Warn      int `json:"warn"`
	Notice    int `json:"notice"`
	OK        int `json:"ok"`
	Unknown   int `json:"unknown"`
	Perpetual int `json:"perpetual"`
	Draft     int `json:"draft"`
	Filed     int `json:"filed"`
	Total     int `json:"total"`
}

// Summarise counts the rows by level.
func Summarise(rows []Row) Counts {
	var c Counts
	for _, row := range rows {
		c.Total++
		if row.Status.Draft {
			c.Draft++
		}
		if row.Status.RenewalFiled {
			c.Filed++
		}
		switch row.Status.Level {
		case LevelLapsed:
			c.Lapsed++
		case LevelUrgent:
			c.Urgent++
		case LevelWarn:
			c.Warn++
		case LevelNotice:
			c.Notice++
		case LevelOK:
			c.OK++
		case LevelUnknown:
			c.Unknown++
		case LevelPerpetual:
			c.Perpetual++
		}
	}
	return c
}

// NextFixedDeadlineAfter is the next occurrence of a month-and-day deadline
// strictly after a date — how a mayor's-permit renewal deadline of 20 January
// relates to a licence that ran to 31 December.
//
// A deadline of 29 February in a year that has no 29 February falls back to the
// last day of that February rather than slipping into March, for the same
// reason a validity period clamps.
func NextFixedDeadlineAfter(after Date, month, day int) Date {
	if after.Zero() || month < 1 || month > 12 || day < 1 || day > 31 {
		return Date{}
	}
	for year := after.Year; year <= after.Year+2; year++ {
		d := day
		if last := DaysInMonth(year, time.Month(month)); d > last {
			d = last
		}
		candidate := Date{Year: year, Month: time.Month(month), Day: d}
		if candidate.After(after) {
			return candidate
		}
	}
	return Date{}
}
