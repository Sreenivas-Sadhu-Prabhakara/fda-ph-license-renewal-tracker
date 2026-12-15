package licences

import (
	"strings"
	"testing"
)

// confirmedLicence is a licence the operator has already checked against the
// issuing office, so the draft machinery stays out of the way of the tests
// about dates.
func confirmedLicence(expires string) Licence {
	l := Licence{
		Kind:           KindFDALTO,
		Authority:      FDA,
		Label:          "FDA Licence to Operate (LTO)",
		Cadence:        Anniversary,
		ValidityMonths: 24,
		ValidityBasis:  FromOperator,
		DeadlineBasis:  FromOperator,
		FeeBasis:       FromOperator,
		Confirmed:      true,
	}
	if expires != "" {
		l.ExpiresOn = MustParseDate(expires)
	}
	return l
}

func TestStatusWindowBoundaries(t *testing.T) {
	// 90, 60 and 30 days, inclusive at each boundary: the day a window names is
	// inside that window and not the one before it.
	cases := []struct {
		name      string
		asOf      string
		wantLevel Level
		wantLeft  int
		wantWin   int
	}{
		{"far out", "2026-01-01", LevelOK, 364, 0},
		{"a day before the first window", "2026-10-01", LevelOK, 91, 0},
		{"exactly 90 days is the first window", "2026-10-02", LevelNotice, 90, 90},
		{"inside the first window", "2026-10-20", LevelNotice, 72, 90},
		{"a day before the second window", "2026-10-31", LevelNotice, 61, 90},
		{"exactly 60 days is the second window", "2026-11-01", LevelWarn, 60, 60},
		{"a day before the final window", "2026-11-30", LevelWarn, 31, 60},
		{"exactly 30 days is the final window", "2026-12-01", LevelUrgent, 30, 30},
		{"one day left", "2026-12-30", LevelUrgent, 1, 30},
		{"the expiry day itself is not lapsed", "2026-12-31", LevelUrgent, 0, 30},
		{"the day after is lapsed", "2027-01-01", LevelLapsed, -1, 0},
	}
	l := confirmedLicence("2026-12-31")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := StatusOf(l, MustParseDate(c.asOf), DefaultWindows(), DefaultCalendar(), MoveEarlier)
			if got.Level != c.wantLevel {
				t.Fatalf("as of %s level = %q, want %q", c.asOf, got.Level, c.wantLevel)
			}
			if got.DaysLeft != c.wantLeft {
				t.Fatalf("as of %s daysLeft = %d, want %d", c.asOf, got.DaysLeft, c.wantLeft)
			}
			if got.WindowDays != c.wantWin {
				t.Fatalf("as of %s windowDays = %d, want %d", c.asOf, got.WindowDays, c.wantWin)
			}
		})
	}
}

func TestExpiryDayReadsAsValidThroughToday(t *testing.T) {
	got := StatusOf(confirmedLicence("2026-12-31"), MustParseDate("2026-12-31"),
		DefaultWindows(), DefaultCalendar(), MoveEarlier)
	if got.Lapsed {
		t.Fatal("the expiry day itself was reported as lapsed")
	}
	if !strings.Contains(got.Label, "today") {
		t.Fatalf("label on the expiry day = %q, want it to say today", got.Label)
	}
}

func TestLapsedNeverReadsAsZeroDaysLeft(t *testing.T) {
	// The trap this tool exists to avoid: a licence that expired months ago
	// must read as lapsed, with how long for, and never as "0 days left".
	cases := []struct {
		name       string
		asOf       string
		wantLapsed int
	}{
		{"the day after expiry", "2027-01-01", 1},
		{"a fortnight after", "2027-01-14", 14},
		{"eight months after", "2027-09-01", 244},
		{"years after, across a leap year", "2029-12-31", 1096},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := StatusOf(confirmedLicence("2026-12-31"), MustParseDate(c.asOf),
				DefaultWindows(), DefaultCalendar(), MoveEarlier)
			if got.Level != LevelLapsed || !got.Lapsed {
				t.Fatalf("as of %s level = %q, want lapsed", c.asOf, got.Level)
			}
			if got.DaysLapsed != c.wantLapsed {
				t.Fatalf("as of %s daysLapsed = %d, want %d", c.asOf, got.DaysLapsed, c.wantLapsed)
			}
			if got.DaysLeft >= 0 {
				t.Fatalf("as of %s daysLeft = %d, want a negative number", c.asOf, got.DaysLeft)
			}
			if !strings.Contains(got.Label, "LAPSED") {
				t.Fatalf("as of %s label = %q, want it to say LAPSED", c.asOf, got.Label)
			}
			if strings.Contains(got.Label, "0 days left") {
				t.Fatalf("as of %s a lapsed licence read as nought days left: %q", c.asOf, got.Label)
			}
			if got.WindowDays != 0 {
				t.Fatalf("as of %s a lapsed licence claimed to be in window %d", c.asOf, got.WindowDays)
			}
		})
	}
}

func TestNoExpiryDateIsNeverAllClear(t *testing.T) {
	l := confirmedLicence("")
	got := StatusOf(l, MustParseDate("2026-06-01"), DefaultWindows(), DefaultCalendar(), MoveEarlier)
	if got.Level != LevelUnknown {
		t.Fatalf("level = %q, want unknown", got.Level)
	}
	if got.Colour == "green" {
		t.Fatal("a licence with no expiry date recorded was shown as green")
	}
	if !got.NeedsAction() {
		t.Fatal("a licence with no expiry date recorded does not need action")
	}
	if !strings.Contains(strings.Join(got.Explain, " "), "never as valid") {
		t.Fatalf("explain = %v, want it to say a blank date is not valid", got.Explain)
	}
}

func TestPerpetualRegistration(t *testing.T) {
	l := Licence{
		Kind: KindSECRegistration, Authority: SEC, Label: "SEC registration",
		Cadence: Perpetual, ValidityBasis: FromStatute, DeadlineBasis: FromStatute,
		Citation: "Republic Act No. 11232, section 11",
	}
	got := StatusOf(l, Today(), DefaultWindows(), DefaultCalendar(), MoveEarlier)
	if got.Level != LevelPerpetual {
		t.Fatalf("level = %q, want perpetual", got.Level)
	}
	if got.NeedsAction() {
		t.Fatal("a perpetual registration was reported as needing action")
	}
	if got.Draft {
		t.Fatal("a statute-sourced row was stamped DRAFT")
	}
	if !strings.Contains(strings.Join(got.Explain, " "), "11232") {
		t.Fatalf("explain = %v, want the citation", got.Explain)
	}
}

func TestLodgeByMovesOffAClosedDay(t *testing.T) {
	cal := phCalendar()
	cases := []struct {
		name       string
		licence    Licence
		wantWanted string
		wantOn     string
		wantMoved  bool
	}{
		{
			name:       "an expiry on a Saturday: lodge by the Friday",
			licence:    confirmedLicence("2027-01-16"),
			wantWanted: "2027-01-16", wantOn: "2027-01-15", wantMoved: true,
		},
		{
			name:       "an expiry on a working day is untouched",
			licence:    confirmedLicence("2027-01-13"),
			wantWanted: "2027-01-13", wantOn: "2027-01-13", wantMoved: false,
		},
		{
			name: "a filing lead lands the deadline on a Sunday",
			licence: func() Licence {
				l := confirmedLicence("2027-02-16")
				l.FilingLeadDays = 30 // 2027-01-17 is a Sunday
				return l
			}(),
			wantWanted: "2027-01-17", wantOn: "2027-01-15", wantMoved: true,
		},
		{
			name: "the statutory 20 January deadline on an entered city fiesta",
			licence: func() Licence {
				l := confirmedLicence("2026-12-31")
				l.Cadence = CalendarYear
				l.FileByMonth, l.FileByDay = 1, 20
				l.DeadlineBasis = FromStatute
				return l
			}(),
			wantWanted: "2027-01-20", wantOn: "2027-01-19", wantMoved: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.licence.LodgeBy(cal, MoveEarlier)
			if got.Wanted.String() != c.wantWanted {
				t.Fatalf("LodgeBy.Wanted = %s, want %s", got.Wanted, c.wantWanted)
			}
			if got.On.String() != c.wantOn {
				t.Fatalf("LodgeBy.On = %s, want %s", got.On, c.wantOn)
			}
			if got.Moved != c.wantMoved {
				t.Fatalf("LodgeBy.Moved = %v, want %v", got.Moved, c.wantMoved)
			}
			// The licence's own expiry date never moves, whatever the
			// calendar says.
			status := StatusOf(c.licence, MustParseDate("2026-12-01"), DefaultWindows(), cal, MoveEarlier)
			if status.ExpiresOn != c.licence.ExpiresOn {
				t.Fatalf("the expiry date moved from %s to %s", c.licence.ExpiresOn, status.ExpiresOn)
			}
		})
	}
}

func TestMayorsPermitLapsesBeforeItsOwnPaymentDeadline(t *testing.T) {
	// The mayor's permit runs to 31 December and the statutory payment window
	// closes on 20 January, so there is a gap in which the permit has lapsed
	// and the renewal is not yet due. The tool must report the lapse — it must
	// not let the later deadline read as cover.
	l := Licence{
		Kind: KindMayorsPermit, Authority: LGU, Label: "Mayor's permit (business permit)",
		Cadence: CalendarYear, ExpiresOn: MustParseDate("2026-12-31"),
		FileByMonth: 1, FileByDay: 20,
		ValidityBasis: FromOperator, DeadlineBasis: FromStatute, FeeBasis: FromOperator,
		Citation: "Republic Act No. 7160, ss. 166-167", Confirmed: true,
	}
	got := StatusOf(l, MustParseDate("2027-01-05"), DefaultWindows(), DefaultCalendar(), MoveEarlier)
	if got.Level != LevelLapsed {
		t.Fatalf("on 5 January the permit reads %q, want lapsed", got.Level)
	}
	if got.LodgeBy.On.String() != "2027-01-20" {
		t.Fatalf("lodge-by = %s, want 2027-01-20", got.LodgeBy.On)
	}
	if got.WorkingDaysToLodge < 1 {
		t.Fatalf("working days to lodge = %d, want at least one", got.WorkingDaysToLodge)
	}
	if !strings.Contains(got.Action, "lapsed") {
		t.Fatalf("action = %q, want it to lead with the lapse", got.Action)
	}
}

func TestRenewalFiledNeverImprovesTheLevel(t *testing.T) {
	filed := MustParseDate("2026-12-20")
	cases := []struct {
		name      string
		asOf      string
		wantLevel Level
	}{
		{"lodged before expiry, still inside the final window", "2026-12-28", LevelUrgent},
		{"lodged before expiry, now lapsed anyway", "2027-01-10", LevelLapsed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := confirmedLicence("2026-12-31")
			l.Filing = &Filing{FiledOn: filed, Reference: "application reference on file"}

			without := StatusOf(confirmedLicence("2026-12-31"), MustParseDate(c.asOf),
				DefaultWindows(), DefaultCalendar(), MoveEarlier)
			with := StatusOf(l, MustParseDate(c.asOf), DefaultWindows(), DefaultCalendar(), MoveEarlier)

			if with.Level != c.wantLevel || with.Level != without.Level {
				t.Fatalf("with a filing the level is %q, without it %q, want %q",
					with.Level, without.Level, c.wantLevel)
			}
			if !with.RenewalFiled || with.FiledOn != filed {
				t.Fatalf("the filing was not reported: %+v", with)
			}
			if !strings.Contains(with.Label, "not yet granted") {
				t.Fatalf("label = %q, want it to say the renewal is not yet granted", with.Label)
			}
			joined := strings.Join(with.Explain, " ")
			if !strings.Contains(joined, "does not by itself extend") {
				t.Fatalf("explain = %v, want it to say lodging does not extend the licence", with.Explain)
			}
			if !strings.Contains(with.Action, "chase") {
				t.Fatalf("action = %q, want it to say chase the office", with.Action)
			}
		})
	}
}

func TestFilingWithNoReferenceSaysSo(t *testing.T) {
	l := confirmedLicence("2026-12-31")
	l.Filing = &Filing{FiledOn: MustParseDate("2026-12-01")}
	got := StatusOf(l, MustParseDate("2026-12-15"), DefaultWindows(), DefaultCalendar(), MoveEarlier)
	if !strings.Contains(strings.Join(got.Explain, " "), "no reference number recorded") {
		t.Fatalf("explain = %v, want it to admit there is no reference", got.Explain)
	}
}

func TestDraftIsStructurallyBlocking(t *testing.T) {
	// A row that relies on a figure the tool could not source is a draft until
	// the operator confirms it, and the stamp is on the row itself and not
	// only in the README.
	cases := []struct {
		name     string
		licence  Licence
		wantDraf bool
		wantWhy  string
	}{
		{
			name: "a practice-sourced validity period blocks",
			licence: func() Licence {
				l := confirmedLicence("2027-06-30")
				l.Confirmed = false
				l.ValidityMonths = 36
				l.ValidityBasis = FromPractice
				return l
			}(),
			wantDraf: true, wantWhy: "validity period",
		},
		{
			name: "confirming it lifts the stamp",
			licence: func() Licence {
				l := confirmedLicence("2027-06-30")
				l.ValidityMonths = 36
				l.ValidityBasis = FromPractice
				l.Confirmed = true
				return l
			}(),
			wantDraf: false,
		},
		{
			name: "an unsourced filing deadline blocks",
			licence: func() Licence {
				l := confirmedLicence("2027-06-30")
				l.Confirmed = false
				l.FilingLeadDays = 45
				l.DeadlineBasis = NotSourced
				return l
			}(),
			wantDraf: true, wantWhy: "filing deadline",
		},
		{
			name: "a fee the tool supplied blocks",
			licence: func() Licence {
				l := confirmedLicence("2027-06-30")
				l.Confirmed = false
				l.FeeCentavos = 105550
				l.FeeBasis = FromPractice
				return l
			}(),
			wantDraf: true, wantWhy: "1,055.50",
		},
		{
			name: "a row the operator typed entirely is not a draft",
			licence: func() Licence {
				l := confirmedLicence("2027-06-30")
				l.Confirmed = false
				return l
			}(),
			wantDraf: false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := StatusOf(c.licence, MustParseDate("2027-01-04"), DefaultWindows(), DefaultCalendar(), MoveEarlier)
			if got.Draft != c.wantDraf {
				t.Fatalf("draft = %v (%v), want %v", got.Draft, got.DraftWhy, c.wantDraf)
			}
			if !c.wantDraf {
				if strings.Contains(got.Label, "DRAFT") {
					t.Fatalf("label = %q, want no DRAFT stamp", got.Label)
				}
				return
			}
			if !strings.HasPrefix(got.Label, "DRAFT · ") {
				t.Fatalf("label = %q, want it stamped DRAFT", got.Label)
			}
			if c.wantWhy != "" && !strings.Contains(strings.Join(got.DraftWhy, " "), c.wantWhy) {
				t.Fatalf("draftWhy = %v, want it to name %q", got.DraftWhy, c.wantWhy)
			}
			if !strings.Contains(strings.Join(got.Explain, " "), "could not source") {
				t.Fatalf("explain = %v, want it to say what could not be sourced", got.Explain)
			}
		})
	}
}

func TestFDALTOShipsNoValidityPeriod(t *testing.T) {
	// The one figure this tool must never guess.
	preset, ok := PresetFor(KindFDALTO)
	if !ok {
		t.Fatal("there is no starting entry for the FDA Licence to Operate")
	}
	if preset.ValidityMonths != 0 {
		t.Fatalf("the FDA LTO starting entry ships a validity of %d months, want none", preset.ValidityMonths)
	}
	if preset.ValidityBasis.Verified() {
		t.Fatalf("the FDA LTO validity basis is %q, want an unverified one", preset.ValidityBasis)
	}
	if note := preset.ToLicence().CadenceNote(); !strings.Contains(note, "ships no validity period") {
		t.Fatalf("cadence note = %q, want it to say the tool ships no period", note)
	}

	// With no date on it the row reads unknown, and the suggestion engine
	// refuses to invent one rather than offering a plausible guess.
	got := StatusOf(preset.ToLicence(), Today(), DefaultWindows(), DefaultCalendar(), MoveEarlier)
	if got.Level != LevelUnknown {
		t.Fatalf("an LTO with no dates reads %q, want unknown", got.Level)
	}
	register := New()
	if _, err := register.AddPreset(KindFDALTO); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	if _, found, note := register.SuggestExpiry(KindFDALTO, MustParseDate("2026-03-01")); found {
		t.Fatalf("the tool worked an LTO expiry out anyway: %q", note)
	} else if !strings.Contains(note, "no validity period") {
		t.Fatalf("suggestion note = %q, want it to say no period is shipped", note)
	}
}

func TestWindowsNormaliseAndValidate(t *testing.T) {
	// Somebody typing the three boxes in reading order must not silently lose
	// every alert.
	got := Windows{NoticeDays: 30, WarnDays: 60, UrgentDays: 90}.Normalise()
	want := Windows{NoticeDays: 90, WarnDays: 60, UrgentDays: 30}
	if got != want {
		t.Fatalf("Normalise = %+v, want %+v", got, want)
	}
	if err := (Windows{NoticeDays: -1}).Validate(); err == nil {
		t.Fatal("a negative window was accepted")
	}
	if err := (Windows{NoticeDays: MaxWindowDays + 1}).Validate(); err == nil {
		t.Fatal("a window beyond the cap was accepted")
	}
	if err := DefaultWindows().Validate(); err != nil {
		t.Fatalf("the default windows do not validate: %v", err)
	}
	if days := DefaultWindows().Days(); days[0] != 90 || days[1] != 60 || days[2] != 30 {
		t.Fatalf("the default windows are %v, want 90/60/30", days)
	}
}

func TestNextFixedDeadlineAfter(t *testing.T) {
	cases := []struct {
		name       string
		after      string
		month, day int
		want       string
	}{
		{"31 December to the following 20 January", "2026-12-31", 1, 20, "2027-01-20"},
		{"a deadline later in the same year", "2027-01-05", 3, 31, "2027-03-31"},
		{"the same date rolls to next year", "2027-01-20", 1, 20, "2028-01-20"},
		{"29 February clamps in an ordinary year", "2026-06-01", 2, 29, "2027-02-28"},
		{"31 April clamps to the 30th", "2026-06-01", 4, 31, "2027-04-30"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := NextFixedDeadlineAfter(MustParseDate(c.after), c.month, c.day)
			if got.String() != c.want {
				t.Fatalf("NextFixedDeadlineAfter(%s, %d, %d) = %s, want %s", c.after, c.month, c.day, got, c.want)
			}
		})
	}
	if got := NextFixedDeadlineAfter(MustParseDate("2026-01-01"), 13, 1); !got.Zero() {
		t.Fatalf("month 13 gave %s, want the zero date", got)
	}
	if got := NextFixedDeadlineAfter(Date{}, 1, 20); !got.Zero() {
		t.Fatalf("the zero date gave %s, want the zero date", got)
	}
}

func TestSummariseCountsEveryLevel(t *testing.T) {
	rows := []Row{
		{Status: Status{Level: LevelLapsed}},
		{Status: Status{Level: LevelUrgent, Draft: true}},
		{Status: Status{Level: LevelWarn, RenewalFiled: true}},
		{Status: Status{Level: LevelNotice}},
		{Status: Status{Level: LevelOK}},
		{Status: Status{Level: LevelUnknown}},
		{Status: Status{Level: LevelPerpetual}},
	}
	got := Summarise(rows)
	want := Counts{Lapsed: 1, Urgent: 1, Warn: 1, Notice: 1, OK: 1, Unknown: 1, Perpetual: 1, Draft: 1, Filed: 1, Total: 7}
	if got != want {
		t.Fatalf("Summarise = %+v, want %+v", got, want)
	}
}
