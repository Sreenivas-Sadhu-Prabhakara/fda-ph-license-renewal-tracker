package licences

import (
	"strings"
	"testing"
)

// phCalendar is a calendar with a few non-working days on it, each carrying the
// instrument the operator read it in. The dates are the operator's own entries
// in these tests and are not shipped by the tool.
func phCalendar() Calendar {
	c := DefaultCalendar()
	c.Holidays = []Holiday{
		{On: MustParseDate("2027-01-01"), Name: "New Year's Day", Source: "entered by the operator"},
		{On: MustParseDate("2027-01-20"), Name: "city fiesta", Source: "city ordinance, entered by the operator"},
		{On: MustParseDate("2027-04-01"), Name: "Maundy Thursday", Source: "proclamation, entered by the operator"},
		{On: MustParseDate("2027-04-02"), Name: "Good Friday", Source: "proclamation, entered by the operator"},
		{On: MustParseDate("2027-06-11"), Name: "no source recorded"},
	}
	return c.Normalise()
}

func TestClosedReason(t *testing.T) {
	cal := phCalendar()
	cases := []struct {
		name     string
		day      string
		closed   bool
		contains string
	}{
		{"an ordinary Wednesday is open", "2027-01-13", false, ""},
		{"a Saturday is closed", "2027-01-16", true, "Saturday"},
		{"a Sunday is closed", "2027-01-17", true, "Sunday"},
		{"an entered holiday is closed and names its source", "2027-01-20", true, "city ordinance"},
		{"a holiday with no source is marked unverified", "2027-06-11", true, "unverified"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reason := cal.ClosedReason(MustParseDate(c.day))
			if (reason != "") != c.closed {
				t.Fatalf("ClosedReason(%s) = %q, closed want %v", c.day, reason, c.closed)
			}
			if c.contains != "" && !strings.Contains(reason, c.contains) {
				t.Fatalf("ClosedReason(%s) = %q, want it to mention %q", c.day, reason, c.contains)
			}
		})
	}

	// A branch that opens on Saturdays says so, and the tool believes it.
	open := DefaultCalendar()
	open.ClosedSaturday = false
	if reason := open.ClosedReason(MustParseDate("2027-01-16")); reason != "" {
		t.Fatalf("with Saturdays open, ClosedReason = %q, want open", reason)
	}
}

func TestResolveMovesOffClosedDays(t *testing.T) {
	cal := phCalendar()
	cases := []struct {
		name     string
		wanted   string
		rule     ClosedDayRule
		wantOn   string
		moved    bool
		whyHas   string
		wantRule ClosedDayRule
	}{
		{
			name: "a working day is left alone", wanted: "2027-01-13", rule: MoveEarlier,
			wantOn: "2027-01-13", moved: false,
		},
		{
			name: "a Saturday moves back to the Friday", wanted: "2027-01-16", rule: MoveEarlier,
			wantOn: "2027-01-15", moved: true, whyHas: "Saturday",
		},
		{
			name: "a Sunday moves forward to the Monday when told to", wanted: "2027-01-17", rule: MoveLater,
			wantOn: "2027-01-18", moved: true, whyHas: "Sunday",
		},
		{
			name: "the statutory 20 January deadline on a city fiesta moves back", wanted: "2027-01-20", rule: MoveEarlier,
			wantOn: "2027-01-19", moved: true, whyHas: "city fiesta",
		},
		{
			name: "a run of holidays is walked through", wanted: "2027-04-02", rule: MoveEarlier,
			wantOn: "2027-03-31", moved: true, whyHas: "Good Friday",
		},
		{
			name: "New Year's Day moves back over the weekend to 31 December", wanted: "2027-01-01", rule: MoveEarlier,
			wantOn: "2026-12-31", moved: true, whyHas: "New Year",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := cal.Resolve(MustParseDate(c.wanted), c.rule)
			if got.On.String() != c.wantOn {
				t.Fatalf("Resolve(%s, %s).On = %s, want %s", c.wanted, c.rule, got.On, c.wantOn)
			}
			if got.Moved != c.moved {
				t.Fatalf("Resolve(%s).Moved = %v, want %v", c.wanted, got.Moved, c.moved)
			}
			// The date the licence actually carries must survive the move, or
			// the screen can only show the moved one.
			if got.Wanted.String() != c.wanted {
				t.Fatalf("Resolve(%s).Wanted = %s, want it kept", c.wanted, got.Wanted)
			}
			if c.whyHas != "" && !strings.Contains(got.Why, c.whyHas) {
				t.Fatalf("Resolve(%s).Why = %q, want it to mention %q", c.wanted, got.Why, c.whyHas)
			}
			if c.moved && got.Why == "" {
				t.Fatalf("Resolve(%s) moved the date without saying why", c.wanted)
			}
		})
	}
}

func TestResolveGivesUpLoudlyOnASolidFortnight(t *testing.T) {
	// A calendar somebody has filled with a month of closed days must not
	// silently return a wrong date. It keeps the date it was given and says
	// plainly that it could not find a working day.
	cal := DefaultCalendar()
	for i := 0; i < 40; i++ {
		cal.Holidays = append(cal.Holidays, Holiday{
			On:     AddDays(MustParseDate("2027-03-01"), -i),
			Name:   "entered by mistake",
			Source: "none",
		})
	}
	cal = cal.Normalise()

	got := cal.Resolve(MustParseDate("2027-03-01"), MoveEarlier)
	if got.Moved {
		t.Fatalf("Resolve claimed to move the date to %s", got.On)
	}
	if got.On.String() != "2027-03-01" {
		t.Fatalf("Resolve.On = %s, want the date it was given back", got.On)
	}
	if !strings.Contains(got.Why, "no working day") {
		t.Fatalf("Resolve.Why = %q, want it to say it could not find a working day", got.Why)
	}
}

func TestResolveOfTheZeroDate(t *testing.T) {
	got := phCalendar().Resolve(Date{}, MoveEarlier)
	if !got.On.Zero() || got.Moved || got.Why != "" {
		t.Fatalf("Resolve of the zero date = %+v, want an untouched zero", got)
	}
}

func TestWorkingDaysBetween(t *testing.T) {
	cal := phCalendar()
	cases := []struct {
		name string
		from string
		to   string
		want int
	}{
		{"one working day, inclusive", "2027-01-13", "2027-01-13", 1},
		{"a closed day alone counts nought", "2027-01-16", "2027-01-16", 0},
		{"a working week", "2027-01-11", "2027-01-15", 5},
		{"a week plus its weekend", "2027-01-11", "2027-01-17", 5},
		{"over the fiesta", "2027-01-18", "2027-01-22", 4},
		{"backwards is nought", "2027-01-15", "2027-01-11", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := cal.WorkingDaysBetween(MustParseDate(c.from), MustParseDate(c.to))
			if got != c.want {
				t.Fatalf("WorkingDaysBetween(%s, %s) = %d, want %d", c.from, c.to, got, c.want)
			}
		})
	}

	if got := cal.WorkingDaysBetween(Date{}, MustParseDate("2027-01-15")); got != 0 {
		t.Fatalf("WorkingDaysBetween from the zero date = %d, want 0", got)
	}
}

func TestAddAndRemoveHoliday(t *testing.T) {
	cal := DefaultCalendar()
	if err := cal.AddHoliday(Holiday{On: MustParseDate("2027-02-25"), Name: "EDSA anniversary", Source: "proclamation"}); err != nil {
		t.Fatalf("AddHoliday: %v", err)
	}
	if cal.IsWorkingDay(MustParseDate("2027-02-25")) {
		t.Fatal("the added holiday still reads as a working day")
	}

	// The same date twice replaces rather than duplicates.
	if err := cal.AddHoliday(Holiday{On: MustParseDate("2027-02-25"), Name: "renamed", Source: "ordinance"}); err != nil {
		t.Fatalf("AddHoliday again: %v", err)
	}
	if len(cal.Holidays) != 1 {
		t.Fatalf("the calendar holds %d entries, want 1", len(cal.Holidays))
	}
	if cal.Holidays[0].Name != "renamed" {
		t.Fatalf("the entry was not replaced: %q", cal.Holidays[0].Name)
	}

	if err := cal.AddHoliday(Holiday{Name: "no date"}); err == nil {
		t.Fatal("a non-working day with no date was accepted")
	}
	if err := cal.AddHoliday(Holiday{On: NewDate(226, 1, 1), Name: "a slipped digit"}); err == nil {
		t.Fatal("a year of 226 was accepted")
	}

	if !cal.RemoveHoliday(MustParseDate("2027-02-25")) {
		t.Fatal("RemoveHoliday did not find the entry")
	}
	if cal.RemoveHoliday(MustParseDate("2027-02-25")) {
		t.Fatal("RemoveHoliday removed the same entry twice")
	}
}

func TestNormaliseCalendarSortsAndNamesTheUnnamed(t *testing.T) {
	cal := Calendar{
		ClosedSaturday: true,
		ClosedSunday:   true,
		Holidays: []Holiday{
			{On: MustParseDate("2027-06-12")},
			{On: MustParseDate("2027-01-01"), Name: "New Year's Day"},
			{Name: "no date at all"},
			{On: MustParseDate("2027-01-01"), Name: "a duplicate"},
		},
	}
	cal = cal.Normalise()
	if len(cal.Holidays) != 2 {
		t.Fatalf("after normalising there are %d entries, want 2", len(cal.Holidays))
	}
	if cal.Holidays[0].On.String() != "2027-01-01" {
		t.Fatalf("the entries are not sorted: first is %s", cal.Holidays[0].On)
	}
	if cal.Holidays[1].Name != "non-working day" {
		t.Fatalf("an unnamed entry reads %q, want a placeholder name", cal.Holidays[1].Name)
	}
}

func TestParseClosedDayRule(t *testing.T) {
	cases := []struct {
		raw     string
		want    ClosedDayRule
		wantErr bool
	}{
		{"", MoveEarlier, false},
		{"earlier", MoveEarlier, false},
		{"LATER", MoveLater, false},
		{"sideways", "", true},
	}
	for _, c := range cases {
		got, err := ParseClosedDayRule(c.raw)
		if (err != nil) != c.wantErr {
			t.Fatalf("ParseClosedDayRule(%q) error = %v", c.raw, err)
		}
		if !c.wantErr && got != c.want {
			t.Fatalf("ParseClosedDayRule(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}
