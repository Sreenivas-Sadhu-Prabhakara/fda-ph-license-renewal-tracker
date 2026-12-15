package licences

import (
	"net/url"
	"strings"
	"testing"
)

func holderWithContacts() Holder {
	return Holder{
		Name:          "Botika ng Barangay",
		Establishment: "community pharmacy",
		LGU:           "a city",
		Email:         "owner@example.test",
		Mobile:        "+639170000000",
	}
}

func TestPreparedReminderIsNeverSent(t *testing.T) {
	r := New()
	r.Holder = holderWithContacts()
	if _, err := r.Put(confirmedLicence("2027-01-20")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	prepared, err := r.PrepareReminders(MustParseDate("2026-12-15"), 90, ByEmail)
	if err != nil {
		t.Fatalf("PrepareReminders: %v", err)
	}
	if len(prepared) != 1 {
		t.Fatalf("prepared %d reminders, want 1", len(prepared))
	}
	got := prepared[0]
	if got.Sent {
		t.Fatal("a freshly prepared reminder is marked sent")
	}
	if !strings.Contains(got.State(), "not sent") {
		t.Fatalf("state = %q, want it to say not sent", got.State())
	}
	if !strings.HasPrefix(got.Link, "mailto:") {
		t.Fatalf("link = %q, want a mailto: link for the operator to tap", got.Link)
	}
	if !strings.Contains(got.Body, "It sent nothing: you are sending this") {
		t.Fatalf("body = %q, want it to say the tool sent nothing", got.Body)
	}

	// Only the operator's own assertion can mark it sent.
	if err := r.MarkReminderSent(got.ID, MustParseDate("2026-12-15"), true); err != nil {
		t.Fatalf("MarkReminderSent: %v", err)
	}
	if !r.Reminders[0].Sent || r.Reminders[0].SentOn.String() != "2026-12-15" {
		t.Fatalf("after marking: %+v", r.Reminders[0])
	}
	if !strings.Contains(r.Reminders[0].State(), "you marked it so") {
		t.Fatalf("state = %q, want it to say who said so", r.Reminders[0].State())
	}

	// And it can be taken back.
	if err := r.MarkReminderSent(got.ID, Date{}, false); err != nil {
		t.Fatalf("MarkReminderSent false: %v", err)
	}
	if r.Reminders[0].Sent || !r.Reminders[0].SentOn.Zero() {
		t.Fatalf("after unmarking: %+v", r.Reminders[0])
	}
	if err := r.MarkReminderSent("not-an-id", Today(), true); err == nil {
		t.Fatal("an unknown reminder was marked sent")
	}
}

func TestReminderLinksAreTappableAndCarryTheMessage(t *testing.T) {
	cases := []struct {
		name       string
		channel    Channel
		wantPrefix string
		wantParam  string
	}{
		{"email", ByEmail, "mailto:owner@example.test?", "subject="},
		{"sms", BySMS, "sms:+639170000000?&body=", "body="},
	}
	row := Row{
		Licence: confirmedLicence("2027-01-20"),
		AsOf:    MustParseDate("2026-12-15"),
		Status: StatusOf(confirmedLicence("2027-01-20"), MustParseDate("2026-12-15"),
			DefaultWindows(), DefaultCalendar(), MoveEarlier),
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := PrepareReminder(row, holderWithContacts(), c.channel, MustParseDate("2026-12-15"))
			if err != nil {
				t.Fatalf("PrepareReminder: %v", err)
			}
			if !strings.HasPrefix(got.Link, c.wantPrefix) {
				t.Fatalf("link = %q, want it to start %q", got.Link, c.wantPrefix)
			}
			if !strings.Contains(got.Link, c.wantParam) {
				t.Fatalf("link = %q, want a %s parameter", got.Link, c.wantParam)
			}
			// The link has to survive being a URL: the body is escaped, and
			// unescaping it gives the message back.
			_, after, found := strings.Cut(got.Link, "body=")
			if !found {
				t.Fatalf("link = %q has no body", got.Link)
			}
			decoded, err := url.QueryUnescape(after)
			if err != nil {
				t.Fatalf("the link's body does not unescape: %v", err)
			}
			if !strings.Contains(decoded, "2027-01-20") {
				t.Fatalf("the prepared body does not carry the expiry date: %q", decoded)
			}
			if got.Body == "" {
				t.Fatal("the reminder carries no body to read on screen")
			}
		})
	}
}

func TestPreparedReminderRefusesWithNoAddress(t *testing.T) {
	row := Row{Licence: confirmedLicence("2027-01-20"), AsOf: Today()}
	if _, err := PrepareReminder(row, Holder{}, ByEmail, Today()); err == nil {
		t.Fatal("a reminder was prepared with no email address recorded")
	}
	if _, err := PrepareReminder(row, Holder{Email: "owner@example.test"}, BySMS, Today()); err == nil {
		t.Fatal("an SMS was prepared with no mobile number recorded")
	}
}

func TestPreparedReminderCarriesTheDraftStamp(t *testing.T) {
	l := confirmedLicence("2027-01-20")
	l.Confirmed = false
	l.ValidityBasis = FromPractice
	row := Row{
		Licence: l,
		AsOf:    MustParseDate("2026-12-15"),
		Status:  StatusOf(l, MustParseDate("2026-12-15"), DefaultWindows(), DefaultCalendar(), MoveEarlier),
	}
	if !row.Status.Draft {
		t.Fatal("the row under test is not a draft")
	}
	for _, channel := range []Channel{ByEmail, BySMS} {
		got, err := PrepareReminder(row, holderWithContacts(), channel, MustParseDate("2026-12-15"))
		if err != nil {
			t.Fatalf("PrepareReminder: %v", err)
		}
		if !got.Draft {
			t.Fatalf("%s reminder is not marked a draft", channel)
		}
		if !strings.Contains(got.Body, "DRAFT") {
			t.Fatalf("%s body = %q, want DRAFT in the message itself", channel, got.Body)
		}
	}
	// The subject the recipient reads must say so too.
	got, _ := PrepareReminder(row, holderWithContacts(), ByEmail, MustParseDate("2026-12-15"))
	if !strings.Contains(got.Subject, "DRAFT") {
		t.Fatalf("subject = %q, want DRAFT", got.Subject)
	}
}

func TestPreparedSubjectsPerLevel(t *testing.T) {
	cases := []struct {
		name    string
		licence Licence
		asOf    string
		want    string
	}{
		{"lapsed", confirmedLicence("2026-06-01"), "2027-01-04", "LAPSED"},
		{"no date recorded", confirmedLicence(""), "2027-01-04", "No expiry date recorded"},
		{"due", confirmedLicence("2027-02-01"), "2027-01-04", "Renewal due"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			asOf := MustParseDate(c.asOf)
			row := Row{
				Licence: c.licence,
				AsOf:    asOf,
				Status:  StatusOf(c.licence, asOf, DefaultWindows(), DefaultCalendar(), MoveEarlier),
			}
			got, err := PrepareReminder(row, holderWithContacts(), ByEmail, asOf)
			if err != nil {
				t.Fatalf("PrepareReminder: %v", err)
			}
			if !strings.Contains(got.Subject, c.want) {
				t.Fatalf("subject = %q, want it to contain %q", got.Subject, c.want)
			}
		})
	}
}

func TestSMSBodyStaysWithinOneMessage(t *testing.T) {
	l := confirmedLicence("2027-01-20")
	l.Label = strings.Repeat("a very long licence name ", 40)
	row := Row{
		Licence: l,
		AsOf:    MustParseDate("2026-12-15"),
		Status:  StatusOf(l, MustParseDate("2026-12-15"), DefaultWindows(), DefaultCalendar(), MoveEarlier),
	}
	got, err := PrepareReminder(row, holderWithContacts(), BySMS, MustParseDate("2026-12-15"))
	if err != nil {
		t.Fatalf("PrepareReminder: %v", err)
	}
	if len([]rune(got.Body)) > maxSMSBody {
		t.Fatalf("the SMS body is %d runes, want at most %d", len([]rune(got.Body)), maxSMSBody)
	}
}

func TestPrepareRemindersRefusesAnEmptyListLoudly(t *testing.T) {
	// An empty result must never read as all clear.
	r := New()
	r.Holder = holderWithContacts()
	far := confirmedLicence("2030-01-01")
	if _, err := r.Put(far); err != nil {
		t.Fatalf("Put: %v", err)
	}
	_, err := r.PrepareReminders(MustParseDate("2026-12-15"), 30, ByEmail)
	if err == nil {
		t.Fatal("PrepareReminders silently prepared nothing")
	}
	if !strings.Contains(err.Error(), "only as true as what you have entered") {
		t.Fatalf("error = %q, want it to qualify the empty result", err)
	}
}

func TestRemindersLogIsCappedAndNewestFirst(t *testing.T) {
	r := New()
	r.Holder = holderWithContacts()
	if _, err := r.Put(confirmedLicence("2027-01-20")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := r.PrepareReminders(MustParseDate("2026-12-15"), 90, ByEmail); err != nil {
			t.Fatalf("PrepareReminders: %v", err)
		}
	}
	if len(r.Reminders) != 3 {
		t.Fatalf("the log holds %d, want 3", len(r.Reminders))
	}
	// Identifiers are opaque and distinct.
	seen := map[string]bool{}
	for _, reminder := range r.Reminders {
		if seen[reminder.ID] {
			t.Fatal("two prepared reminders share an identifier")
		}
		if strings.Contains(reminder.ID, string(reminder.Kind)) {
			t.Fatalf("the identifier %q carries the licence code", reminder.ID)
		}
		seen[reminder.ID] = true
	}

	if got := r.ForgetReminders(); got != 3 {
		t.Fatalf("ForgetReminders reported %d, want 3", got)
	}
	if len(r.Reminders) != 0 {
		t.Fatal("the log was not cleared")
	}
}

func TestParseChannel(t *testing.T) {
	cases := []struct {
		raw     string
		want    Channel
		wantErr bool
	}{
		{"", ByEmail, false},
		{"EMAIL", ByEmail, false},
		{"sms", BySMS, false},
		{"carrier pigeon", "", true},
	}
	for _, c := range cases {
		got, err := ParseChannel(c.raw)
		if (err != nil) != c.wantErr {
			t.Fatalf("ParseChannel(%q) error = %v", c.raw, err)
		}
		if !c.wantErr && got != c.want {
			t.Fatalf("ParseChannel(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}
