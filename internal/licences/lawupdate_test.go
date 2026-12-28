package licences

import (
	"strings"
	"testing"
)

// savedDOHRow is a DOH row as the version before 22 December 2026 stored it.
func savedDOHRow(issued string) Licence {
	return Licence{
		Kind: KindDOHFacilityLTO, Authority: DOH, Label: "DOH Licence to Operate — health facility",
		Number: "PCF-1", IssuedOn: MustParseDate(issued), ExpiresOn: EndOfYear(MustParseDate(issued)),
		Cadence: CalendarYear, ValidityBasis: FromPractice, DeadlineBasis: NotSourced,
		Note:      dohCycleNoteUntil2026 + " " + dohOfficeNote,
		Checklist: []ChecklistItem{{Text: "Pay the assessed fee and keep the receipt", Done: true}},
	}
}

func registerWith(t *testing.T, l Licence) *Register {
	t.Helper()
	r := New()
	if _, err := r.Put(l); err != nil {
		t.Fatalf("Put: %v", err)
	}
	r.Normalise()
	return r
}

func TestNoStartingEntryIsOutOfDate(t *testing.T) {
	r := New()
	if _, err := r.AddAllPresets(); err != nil {
		t.Fatal(err)
	}
	for _, row := range r.Dashboard(Today()) {
		if row.LawUpdate != nil {
			t.Errorf("%s ships out of date: %s", row.Licence.Kind, row.LawUpdate.Text)
		}
	}
	for _, p := range AllPresets() {
		if p.Kind != KindDOHFacilityLTO && p.Kind != KindDOHPrimaryCare && p.Kind != KindBarangayClear {
			continue
		}
		if clip(p.Note) != p.Note {
			t.Errorf("the %s note is cut off when it is saved", p.Kind)
		}
	}
}

func TestASavedDOHRowIsNamedAndNotChanged(t *testing.T) {
	r := registerWith(t, savedDOHRow("2026-10-14"))
	row := r.Dashboard(MustParseDate("2026-12-22"))[0]
	if row.Licence.Cadence != CalendarYear || row.Licence.ExpiresOn.String() != "2026-12-31" {
		t.Fatalf("the saved row changed by itself: %+v", row.Licence)
	}
	if row.LawUpdate == nil || !strings.Contains(row.LawUpdate.Text, "2026-12-31") || len(row.LawUpdate.Actions) != 2 {
		t.Fatalf("the saved row is not named as out of date: %+v", row.LawUpdate)
	}
	if got, found, _ := r.SuggestExpiry(KindDOHFacilityLTO, MustParseDate("2026-10-14")); found {
		t.Fatalf("an out-of-date row still suggests %s", got)
	}

	// Confirmed before the correction: still asked about. After it: theirs.
	for on, asked := range map[string]bool{"2026-12-21": true, "2026-12-22": false} {
		if err := r.Confirm(KindDOHFacilityLTO, MustParseDate(on), ""); err != nil {
			t.Fatal(err)
		}
		if got := r.Dashboard(Today())[0].LawUpdate != nil; got != asked {
			t.Errorf("confirmed on %s: asked about = %v, want %v", on, got, asked)
		}
	}
}

func TestTakingThreeYears(t *testing.T) {
	r := registerWith(t, savedDOHRow("2026-10-14"))
	l, err := r.TakeLawUpdate(KindDOHFacilityLTO, takePrimaryCare)
	if err != nil {
		t.Fatal(err)
	}
	if l.Cadence != Anniversary || l.ValidityMonths != 36 || l.ValidityBasis != FromStatute || !strings.Contains(l.Citation, "2020-0047") {
		t.Fatalf("the cycle was not corrected: %+v", l)
	}
	if strings.Contains(l.Note, "calendar year") || !strings.Contains(l.Note, "three years") {
		t.Fatalf("the note still reads %q", l.Note)
	}
	if l.ExpiresOn.String() != "2026-12-31" || l.Number != "PCF-1" || !l.Checklist[0].Done {
		t.Fatalf("something the operator typed changed: %+v", l)
	}
	// The date is a second, separate press.
	if l.LawUpdate() == nil {
		t.Fatal("the old expiry date is left standing without a word")
	}
	if l, err = r.TakeLawUpdate(KindDOHFacilityLTO, takeThreeYears); err != nil || l.ExpiresOn.String() != "2029-10-13" {
		t.Fatalf("expiry = %s, %v; want 2029-10-13", l.ExpiresOn, err)
	}
	if l.LawUpdate() != nil {
		t.Fatalf("still asked about: %s", l.LawUpdate().Text)
	}
	if _, err = r.TakeLawUpdate(KindDOHFacilityLTO, takeThreeYears); err == nil {
		t.Fatal("a correction nobody offered was taken")
	}
}

func TestAnotherDOHFacilityTypeGetsNoPeriod(t *testing.T) {
	saved := savedDOHRow("2026-10-14")
	saved.Note = dohCycleNoteUntil2026 + " Ask for Ana."
	r := registerWith(t, saved)
	l, err := r.TakeLawUpdate(KindDOHFacilityLTO, takeOtherType)
	if err != nil {
		t.Fatal(err)
	}
	if l.Cadence != Anniversary || l.ValidityMonths != 0 || l.ValidityBasis != NotSourced {
		t.Fatalf("got %+v", l)
	}
	if !strings.HasSuffix(l.Note, " Ask for Ana.") || strings.Contains(l.Note, "calendar year") {
		t.Fatalf("the operator's own words were lost, or the old ones kept: %q", l.Note)
	}
	// The 31 December the old cycle wrote is still on the row: it must stay
	// named and stay DRAFT, not turn into a date the tool stands behind.
	row := r.Dashboard(MustParseDate("2026-12-28"))[0]
	if row.LawUpdate == nil || !strings.Contains(row.LawUpdate.Text, "2026-12-31") || row.LawUpdate.Actions == nil || !row.Status.Draft {
		t.Fatalf("the guessed expiry lost its warning: %+v draft=%v", row.LawUpdate, row.Status.Draft)
	}
	// Typing the date printed on the licence settles it.
	l.ExpiresOn = MustParseDate("2027-01-13")
	if _, err := r.Put(l); err != nil {
		t.Fatal(err)
	}
	if row = r.Dashboard(MustParseDate("2026-12-28"))[0]; row.LawUpdate != nil || row.Status.Draft {
		t.Fatalf("the printed date is still questioned: %+v draft=%v", row.LawUpdate, row.Status.Draft)
	}
}

func TestASavedBarangayRowMovesToTheCityHall(t *testing.T) {
	r := registerWith(t, Licence{
		Kind: KindBarangayClear, Authority: LGU, Label: "Barangay clearance", Office: barangayOfficeUntil2026,
		Cadence: CalendarYear, ExpiresOn: MustParseDate("2026-12-31"), Citation: barangayCitationUntil2026,
		Note:      "Section 152 puts this first. " + barangayWhereNoteUntil2026,
		Checklist: []ChecklistItem{{Text: barangayPayLineUntil2026, Done: true}, {Text: "Bring the cat"}},
	})
	if r.Dashboard(Today())[0].LawUpdate == nil {
		t.Fatal("a row that sends the owner to the barangay is not named")
	}
	l, err := r.TakeLawUpdate(KindBarangayClear, takeCityHall)
	if err != nil {
		t.Fatal(err)
	}
	if l.LawUpdate() != nil || l.Office != barangayOffice || !strings.Contains(l.Note, "11032") {
		t.Fatalf("not corrected: %+v", l)
	}
	if l.Checklist[0].Text != barangayPayLine || !l.Checklist[0].Done || l.Checklist[1].Text != "Bring the cat" {
		t.Fatalf("checklist = %+v", l.Checklist)
	}
	if l.ExpiresOn.String() != "2026-12-31" {
		t.Fatal("the expiry date changed")
	}
}
