package licences

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// A licence expires on the day printed on it whether or not anybody is at the
// counter. What moves when the office is shut is the last day you can actually
// do something about it — lodge the renewal, pay the fee, collect the
// certificate. This file is that distinction, and nothing else.
//
// Philippine regular and special non-working holidays are proclaimed year by
// year by presidential proclamation, and local holidays are declared by the
// city or municipality. There is therefore no list this tool could ship that
// would be right for your year and your city, so it ships NONE: the holiday
// list is yours to enter, each entry carrying the proclamation or ordinance
// you took it from. Saturdays and Sundays are the only closed days the tool
// assumes, and even those are a default you can turn off for an office that
// opens on a Saturday.

// Holiday is one non-working day the operator entered, with the instrument it
// came from so the next person can check it.
type Holiday struct {
	On   Date   `json:"on"`
	Name string `json:"name"`
	// Source is the proclamation, ordinance or memorandum the operator read it
	// in — "Proclamation No. 727, s. 2024", "Quezon City Ordinance ...". It is
	// free text because this tool cannot verify it; an empty source is shown
	// as unverified rather than silently accepted.
	Source string `json:"source"`
}

// Calendar is which days the issuing offices are shut.
type Calendar struct {
	// ClosedSaturday and ClosedSunday default to true. A one-stop shop that
	// opens on a January Saturday is a real thing, so both are editable.
	ClosedSaturday bool      `json:"closedSaturday"`
	ClosedSunday   bool      `json:"closedSunday"`
	Holidays       []Holiday `json:"holidays"`
}

// DefaultCalendar closes Saturday and Sunday and holds no holidays at all.
func DefaultCalendar() Calendar {
	return Calendar{ClosedSaturday: true, ClosedSunday: true, Holidays: []Holiday{}}
}

// Normalise tidies a calendar loaded from disk: it clips the text, drops an
// entry with no date, de-duplicates by date and sorts.
func (c Calendar) Normalise() Calendar {
	seen := make(map[Date]bool, len(c.Holidays))
	kept := make([]Holiday, 0, len(c.Holidays))
	for _, h := range c.Holidays {
		h.Name = clip(h.Name)
		h.Source = clip(h.Source)
		if h.On.Zero() || seen[h.On] {
			continue
		}
		if h.Name == "" {
			h.Name = "non-working day"
		}
		seen[h.On] = true
		kept = append(kept, h)
		if len(kept) >= MaxHolidays {
			break
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].On.Before(kept[j].On) })
	c.Holidays = kept
	return c
}

// AddHoliday puts one non-working day on the calendar, replacing any entry on
// the same date.
func (c *Calendar) AddHoliday(h Holiday) error {
	if h.On.Zero() {
		return fmt.Errorf("a non-working day needs a date")
	}
	if err := boundYear(h.On, "non-working day"); err != nil {
		return err
	}
	if len(c.Holidays) >= MaxHolidays {
		return fmt.Errorf("this calendar already holds %d non-working days, which is as many as the tool keeps", MaxHolidays)
	}
	for i, existing := range c.Holidays {
		if existing.On.Equal(h.On) {
			c.Holidays[i] = h
			*c = c.Normalise()
			return nil
		}
	}
	c.Holidays = append(c.Holidays, h)
	*c = c.Normalise()
	return nil
}

// RemoveHoliday drops one non-working day and reports whether there was one.
func (c *Calendar) RemoveHoliday(on Date) bool {
	for i, existing := range c.Holidays {
		if existing.On.Equal(on) {
			c.Holidays = append(c.Holidays[:i], c.Holidays[i+1:]...)
			return true
		}
	}
	return false
}

// ClosedReason says why an office is shut on a day, or returns an empty string
// for an ordinary working day. The reason is carried all the way to the screen:
// a date that moved must always say what moved it.
func (c Calendar) ClosedReason(d Date) string {
	if d.Zero() {
		return ""
	}
	for _, h := range c.Holidays {
		if h.On.Equal(d) {
			if h.Source == "" {
				return h.Name + " (no source recorded — unverified)"
			}
			return h.Name + " (" + h.Source + ")"
		}
	}
	switch d.Weekday() {
	case time.Saturday:
		if c.ClosedSaturday {
			return "a Saturday"
		}
	case time.Sunday:
		if c.ClosedSunday {
			return "a Sunday"
		}
	}
	return ""
}

// IsWorkingDay is the plain question.
func (c Calendar) IsWorkingDay(d Date) bool { return !d.Zero() && c.ClosedReason(d) == "" }

// ClosedDayRule is what to do when the day you have to act on is one the
// offices are shut.
type ClosedDayRule string

const (
	// MoveEarlier brings the date back to the last working day before it. This
	// is the default, and it is this tool's own conservative convention rather
	// than anybody's rule: acting early can never make you late, and acting
	// late can.
	MoveEarlier ClosedDayRule = "earlier"
	// MoveLater pushes the date on to the next working day. Use it only where
	// the office named against the licence has told you in writing that it
	// honours a deadline falling on a non-working day on the following working
	// day. The tool does not assert that anybody does.
	MoveLater ClosedDayRule = "later"
)

// Label is how the rule is written in the interface.
func (r ClosedDayRule) Label() string {
	switch r {
	case MoveLater:
		return "the next working day after it (only if your office has told you so)"
	default:
		return "the last working day before it (safe)"
	}
}

// ParseClosedDayRule reads the rule, defaulting a blank one to the safe side.
func ParseClosedDayRule(raw string) (ClosedDayRule, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(MoveEarlier):
		return MoveEarlier, nil
	case string(MoveLater):
		return MoveLater, nil
	default:
		return "", fmt.Errorf("%q is not a rule for a closed day: use %q or %q", raw, MoveEarlier, MoveLater)
	}
}

// ActionDay is a date you have to do something on, after the calendar has had
// its say. Both the date asked for and the date it became are kept, because a
// screen that shows only the moved date hides the deadline the licence
// actually carries.
type ActionDay struct {
	// Wanted is the date the arithmetic produced before the calendar was
	// consulted — the expiry itself, or the statutory deadline.
	Wanted Date `json:"wanted"`
	// On is the day to act, after any move.
	On Date `json:"on"`
	// Moved says the two differ.
	Moved bool `json:"moved"`
	// Why names what shut the office, and in which direction the date went.
	// Empty when nothing moved.
	Why string `json:"why"`
	// Rule is the rule applied, so the screen can say whose choice it was.
	Rule ClosedDayRule `json:"rule"`
}

// maxCalendarWalk stops a search for a working day if somebody fills the
// calendar with a solid month of holidays. Fourteen days is already far longer
// than any real run of closed days, and the walk reporting that it could not
// find one is a loud failure rather than a silent wrong date.
const maxCalendarWalk = 14

// Resolve answers "which day do I actually have to act on", given a date the
// arithmetic produced. A working day comes back untouched.
//
// Where the offices are shut it moves by the rule and says so. Where it cannot
// find a working day within a fortnight it gives up loudly: On stays at Wanted
// and Why explains that the calendar has no working day near it, because a
// quietly wrong deadline is worse than an obviously unanswered one.
func (c Calendar) Resolve(wanted Date, rule ClosedDayRule) ActionDay {
	out := ActionDay{Wanted: wanted, On: wanted, Rule: rule}
	if wanted.Zero() {
		return out
	}
	reason := c.ClosedReason(wanted)
	if reason == "" {
		return out
	}

	step := -1
	direction := "the last working day before it"
	if rule == MoveLater {
		step = 1
		direction = "the next working day after it"
	}
	for i := 1; i <= maxCalendarWalk; i++ {
		candidate := AddDays(wanted, step*i)
		if c.IsWorkingDay(candidate) {
			out.On = candidate
			out.Moved = true
			out.Why = fmt.Sprintf("%s is %s, so this tool moved it to %s, %s",
				wanted, reason, candidate, direction)
			return out
		}
	}
	out.Why = fmt.Sprintf("%s is %s, and the calendar you entered has no working day within %d days of it — check your non-working days",
		wanted, reason, maxCalendarWalk)
	return out
}

// WorkingDaysBetween counts the working days from a up to and including b,
// used to say how many counter days are left to lodge a renewal. It is nought
// when b is before a. A long span is capped so a slipped year cannot make the
// tool walk through four hundred thousand days.
func (c Calendar) WorkingDaysBetween(a, b Date) int {
	if a.Zero() || b.Zero() || b.Before(a) {
		return 0
	}
	span := DaysBetween(a, b)
	if span > MaxWorkingDaySpan {
		span = MaxWorkingDaySpan
	}
	count := 0
	for i := 0; i <= span; i++ {
		if c.IsWorkingDay(AddDays(a, i)) {
			count++
		}
	}
	return count
}
