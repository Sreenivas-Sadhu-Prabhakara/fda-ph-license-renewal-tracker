package licences

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPutValidatesRatherThanRepairs(t *testing.T) {
	cases := []struct {
		name    string
		licence Licence
		wantErr string
	}{
		{
			name:    "a licence with no code",
			licence: Licence{Label: "something"},
			wantErr: "short code",
		},
		{
			name:    "a code with spaces in it",
			licence: Licence{Kind: "fda lto", Label: "FDA LTO"},
			wantErr: "a-z",
		},
		{
			name:    "an expiry before the issue date",
			licence: Licence{Kind: KindFDALTO, Label: "LTO", IssuedOn: MustParseDate("2026-06-01"), ExpiresOn: MustParseDate("2026-05-01")},
			wantErr: "before it was issued",
		},
		{
			name:    "a perpetual registration with an expiry date",
			licence: Licence{Kind: KindSECRegistration, Label: "SEC", Cadence: Perpetual, ExpiresOn: MustParseDate("2030-01-01")},
			wantErr: "cannot both never expire",
		},
		{
			name:    "a year that is a slipped digit",
			licence: Licence{Kind: KindFDALTO, Label: "LTO", ExpiresOn: NewDate(226, 12, 31)},
			wantErr: "typing slip",
		},
		{
			name:    "half a fixed deadline",
			licence: Licence{Kind: KindMayorsPermit, Label: "Mayor's permit", FileByMonth: 1},
			wantErr: "both a month and a day",
		},
		{
			name:    "a validity longer than the cap",
			licence: Licence{Kind: KindFDALTO, Label: "LTO", ValidityMonths: MaxValidityMonths + 1},
			wantErr: "not a period this tool will take",
		},
		{
			name:    "a filing lead longer than the cap",
			licence: Licence{Kind: KindFDALTO, Label: "LTO", FilingLeadDays: MaxFilingLeadDays + 1},
			wantErr: "not one this tool will take",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := New()
			_, err := r.Put(c.licence)
			if err == nil {
				t.Fatalf("Put accepted %+v", c.licence)
			}
			if !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("Put error = %q, want it to mention %q", err, c.wantErr)
			}
			if len(r.Licences) != 0 {
				t.Fatal("a rejected licence still landed on the register")
			}
		})
	}
}

func TestPutReplacesAndKeepsWhatTheFormDoesNotCarry(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindFDALTO); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	doc, err := NewVaultDoc(KindFDALTO, "LTO scan", "scan.pdf", "")
	if err != nil {
		t.Fatalf("NewVaultDoc: %v", err)
	}
	doc.Bytes = 100
	if err := r.AddVaultDoc(doc); err != nil {
		t.Fatalf("AddVaultDoc: %v", err)
	}
	// Give the row a term, then renew it, so there is a history to preserve.
	first, _ := r.Find(KindFDALTO)
	first.Number = "LTO-1"
	first.IssuedOn = MustParseDate("2024-01-01")
	first.ExpiresOn = MustParseDate("2026-01-01")
	if _, err := r.Put(first); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := r.RecordGrant(KindFDALTO, "LTO-2", MustParseDate("2026-01-02"), MustParseDate("2028-01-01"), MustParseDate("2026-01-05")); err != nil {
		t.Fatalf("RecordGrant: %v", err)
	}

	// A form that does not carry the vault index or the renewal history must
	// not erase them.
	edited, _ := r.Find(KindFDALTO)
	edited.VaultDocs = nil
	edited.History = nil
	edited.Number = "LTO-3"
	saved, err := r.Put(edited)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if len(saved.VaultDocs) != 1 {
		t.Fatalf("the vault index was erased by an edit: %v", saved.VaultDocs)
	}
	if len(saved.History) != 1 {
		t.Fatalf("the renewal history was erased by an edit: %v", saved.History)
	}
	if len(r.Licences) != 1 {
		t.Fatalf("the register holds %d rows, want 1", len(r.Licences))
	}
}

func TestChangingAFigureMakesItTheOperatorsOwn(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindPRCPharmacist); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	before, _ := r.Find(KindPRCPharmacist)
	if before.ValidityBasis.Verified() {
		t.Fatalf("the starting entry's validity basis is %q, want an unverified one", before.ValidityBasis)
	}

	edited := before
	edited.ValidityMonths = 48 // the operator read it off the card
	saved, err := r.Put(edited)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if saved.ValidityBasis != FromOperator {
		t.Fatalf("after an edit the validity basis is %q, want the operator's own", saved.ValidityBasis)
	}
	if len(saved.unverifiedFigures()) != 0 {
		t.Fatalf("the row still reports unverified figures: %v", saved.unverifiedFigures())
	}

	// A fee the operator typed is theirs too.
	edited = saved
	edited.FeeCentavos = 50000
	saved, err = r.Put(edited)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if saved.FeeBasis != FromOperator {
		t.Fatalf("after typing a fee the basis is %q, want the operator's own", saved.FeeBasis)
	}
}

func TestConfirmAndUnconfirm(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindPRCPharmacist); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	row := r.Dashboard(Today())[0]
	if !row.Status.Draft {
		t.Fatal("a PRC registration from the starting list is not a draft")
	}

	if err := r.Confirm(KindPRCPharmacist, MustParseDate("2026-12-15"), "rang the regional office"); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	row = r.Dashboard(Today())[0]
	if row.Status.Draft {
		t.Fatal("the row is still a draft after being confirmed")
	}
	if row.Licence.ConfirmedOn.String() != "2026-12-15" {
		t.Fatalf("confirmedOn = %s, want the date given", row.Licence.ConfirmedOn)
	}

	if err := r.Unconfirm(KindPRCPharmacist); err != nil {
		t.Fatalf("Unconfirm: %v", err)
	}
	if !r.Dashboard(Today())[0].Status.Draft {
		t.Fatal("the row is not a draft again after being unconfirmed")
	}
	if err := r.Confirm("not-on-the-register", Today(), ""); err == nil {
		t.Fatal("Confirm accepted a licence that is not on the register")
	}
}

func TestFilingAndGrantCloseTheLoop(t *testing.T) {
	r := New()
	if _, err := r.Put(confirmedLicence("2026-12-31")); err != nil {
		t.Fatalf("Put: %v", err)
	}

	if err := r.RecordFiling(KindFDALTO, Filing{}); err == nil {
		t.Fatal("a filing with no date was accepted")
	}
	if err := r.RecordFiling(KindFDALTO, Filing{
		FiledOn:   MustParseDate("2026-11-20"),
		Reference: "application reference",
	}); err != nil {
		t.Fatalf("RecordFiling: %v", err)
	}
	row := r.Dashboard(MustParseDate("2026-12-05"))[0]
	if !row.Status.RenewalFiled {
		t.Fatal("the lodged renewal is not on the dashboard")
	}
	// The filing must not have touched the dates.
	if row.Licence.ExpiresOn.String() != "2026-12-31" {
		t.Fatalf("the expiry moved to %s when a filing was recorded", row.Licence.ExpiresOn)
	}

	if err := r.RecordGrant(KindFDALTO, "LTO-NEW", MustParseDate("2027-01-02"), MustParseDate("2029-01-01"), MustParseDate("2027-01-04")); err != nil {
		t.Fatalf("RecordGrant: %v", err)
	}
	after, _ := r.Find(KindFDALTO)
	if after.Filing != nil {
		t.Fatal("the lodged filing was not cleared when the renewal was granted")
	}
	if after.ExpiresOn.String() != "2029-01-01" || after.Number != "LTO-NEW" {
		t.Fatalf("the new term was not recorded: %+v", after)
	}
	if len(after.History) != 1 {
		t.Fatalf("the superseded term was not kept: %v", after.History)
	}
	if after.History[0].ExpiresOn.String() != "2026-12-31" {
		t.Fatalf("the superseded term reads %+v, want the old expiry", after.History[0])
	}
	if after.History[0].SupersededOn.String() != "2027-01-04" {
		t.Fatalf("supersededOn = %s, want the day it was recorded", after.History[0].SupersededOn)
	}

	if err := r.ClearFiling(KindFDALTO); err == nil {
		t.Fatal("ClearFiling cleared a filing that was not there")
	}
}

func TestRecordGrantRefusesWhatItCannotRecord(t *testing.T) {
	r := New()
	if _, err := r.Put(confirmedLicence("2026-12-31")); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := r.RecordGrant(KindFDALTO, "", Date{}, Date{}, Today()); err == nil {
		t.Fatal("a grant with no expiry date was accepted")
	}
	if err := r.RecordGrant(KindFDALTO, "", MustParseDate("2027-06-01"), MustParseDate("2027-01-01"), Today()); err == nil {
		t.Fatal("a grant expiring before it was issued was accepted")
	}
	if _, err := r.Put(Licence{Kind: KindSECRegistration, Label: "SEC", Cadence: Perpetual}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if err := r.RecordGrant(KindSECRegistration, "", Date{}, MustParseDate("2030-01-01"), Today()); err == nil {
		t.Fatal("a renewal was recorded against a registration that does not expire")
	}
}

func TestRecordGrantPutsAnUnsourcedRowBackToDraft(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindDTIBusinessName); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	if err := r.Confirm(KindDTIBusinessName, Today(), "checked the certificate"); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if err := r.RecordGrant(KindDTIBusinessName, "BN-2", MustParseDate("2027-01-10"), MustParseDate("2032-01-09"), MustParseDate("2027-01-10")); err != nil {
		t.Fatalf("RecordGrant: %v", err)
	}
	after, _ := r.Find(KindDTIBusinessName)
	if after.Confirmed {
		t.Fatal("a new term left the row confirmed although its period is still unsourced")
	}
	for _, item := range after.Checklist {
		if item.Done {
			t.Fatal("the renewal checklist was not reset for the new term")
		}
	}
}

func TestDashboardOrdersWorstFirst(t *testing.T) {
	r := New()
	add := func(kind Kind, label, expires string) {
		l := confirmedLicence(expires)
		l.Kind = kind
		l.Label = label
		if _, err := r.Put(l); err != nil {
			t.Fatalf("Put %s: %v", kind, err)
		}
	}
	add("a-ok", "far out", "2028-01-01")
	add("b-lapsed", "lapsed", "2026-06-01")
	add("c-urgent", "urgent", "2027-01-20")
	add("d-unknown", "no date", "")
	add("e-notice", "notice", "2027-03-20")

	rows := r.Dashboard(MustParseDate("2027-01-04"))
	want := []Level{LevelLapsed, LevelUrgent, LevelUnknown, LevelNotice, LevelOK}
	if len(rows) != len(want) {
		t.Fatalf("the dashboard has %d rows, want %d", len(rows), len(want))
	}
	for i, level := range want {
		if rows[i].Status.Level != level {
			t.Fatalf("row %d is %q, want %q", i, rows[i].Status.Level, level)
		}
	}
}

func TestDueWithinAlwaysKeepsALapsedLicence(t *testing.T) {
	// The dangerous bug class: a licence that lapsed long ago dropping off the
	// list because it is outside the window.
	r := New()
	long := confirmedLicence("2020-01-01")
	long.Kind = "long-lapsed"
	long.Label = "lapsed years ago"
	if _, err := r.Put(long); err != nil {
		t.Fatalf("Put: %v", err)
	}
	blank := confirmedLicence("")
	blank.Kind = "no-date"
	blank.Label = "no date recorded"
	if _, err := r.Put(blank); err != nil {
		t.Fatalf("Put: %v", err)
	}
	far := confirmedLicence("2030-01-01")
	far.Kind = "far-out"
	far.Label = "years away"
	if _, err := r.Put(far); err != nil {
		t.Fatalf("Put: %v", err)
	}

	rows := r.DueWithin(MustParseDate("2027-01-04"), 30)
	if len(rows) != 2 {
		t.Fatalf("DueWithin returned %d rows, want the lapsed one and the undated one", len(rows))
	}
	labels := rows[0].Licence.Label + "|" + rows[1].Licence.Label
	if !strings.Contains(labels, "lapsed years ago") || !strings.Contains(labels, "no date recorded") {
		t.Fatalf("DueWithin returned %q", labels)
	}
}

func TestRemoveAndFind(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindMayorsPermit); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	if _, found := r.Find(KindMayorsPermit); !found {
		t.Fatal("the licence just added was not found")
	}
	if !r.Remove(KindMayorsPermit) {
		t.Fatal("Remove did not find the licence")
	}
	if r.Remove(KindMayorsPermit) {
		t.Fatal("Remove removed the same licence twice")
	}
	if _, found := r.Find(KindMayorsPermit); found {
		t.Fatal("the removed licence is still on the register")
	}
}

func TestPresetsAndGaps(t *testing.T) {
	r := New()
	if len(r.Gaps()) != len(AllPresets()) {
		t.Fatalf("an empty register has %d gaps, want %d", len(r.Gaps()), len(AllPresets()))
	}
	added, err := r.AddAllPresets()
	if err != nil {
		t.Fatalf("AddAllPresets: %v", err)
	}
	if len(added) != len(AllPresets()) {
		t.Fatalf("AddAllPresets added %d, want %d", len(added), len(AllPresets()))
	}
	if len(r.Gaps()) != 0 {
		t.Fatalf("after adding every starting entry there are still %d gaps", len(r.Gaps()))
	}

	// Adding a starting entry twice must never wipe what the operator typed.
	edited, _ := r.Find(KindFDALTO)
	edited.ExpiresOn = MustParseDate("2027-05-05")
	edited.Number = "the operator's own number"
	if _, err := r.Put(edited); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if _, err := r.AddPreset(KindFDALTO); err != nil {
		t.Fatalf("AddPreset again: %v", err)
	}
	again, _ := r.Find(KindFDALTO)
	if again.ExpiresOn.String() != "2027-05-05" || again.Number == "" {
		t.Fatalf("adding the starting entry again overwrote the operator's data: %+v", again)
	}

	if _, err := r.AddPreset("no-such-licence"); err == nil {
		t.Fatal("AddPreset accepted a code with no starting entry")
	}
}

func TestEveryPresetCarriesItsSourcing(t *testing.T) {
	for _, p := range AllPresets() {
		t.Run(string(p.Kind), func(t *testing.T) {
			if p.Label == "" || p.Office == "" || p.Note == "" {
				t.Fatalf("the starting entry is missing its label, office or note: %+v", p)
			}
			if p.Citation == "" {
				t.Fatal("the starting entry carries no citation")
			}
			if _, err := ParseKind(string(p.Kind)); err != nil {
				t.Fatalf("the code is not a valid slug: %v", err)
			}
			if _, err := ParseAuthority(string(p.Authority)); err != nil {
				t.Fatalf("the authority is not one the tool knows: %v", err)
			}
			if _, err := ParseCadence(string(p.Cadence)); err != nil {
				t.Fatalf("the cadence is not one the tool knows: %v", err)
			}
			// A shipped period that is not sourced to a named instrument must
			// be flagged, so that the row blocks until it is confirmed.
			if p.ValidityMonths > 0 && p.ValidityBasis == FromStatute && p.Citation == "" {
				t.Fatal("a period claimed as statutory carries no citation")
			}
			l := p.ToLicence()
			if err := l.Validate(); err != nil {
				t.Fatalf("the starting entry does not validate: %v", err)
			}
			if len(l.unverifiedFigures()) > 0 && l.Confirmed {
				t.Fatal("a starting entry with unsourced figures ships as confirmed")
			}
		})
	}
}

func TestSuggestExpiryPerCadence(t *testing.T) {
	r := New()
	if _, err := r.AddAllPresets(); err != nil {
		t.Fatalf("AddAllPresets: %v", err)
	}
	cases := []struct {
		name      string
		kind      Kind
		issuedOn  string
		wantFound bool
		want      string
		noteHas   string
	}{
		{"the FDA LTO: no period is shipped", KindFDALTO, "2026-03-01", false, "", "no validity period"},
		{"the DTI business name runs five years", KindDTIBusinessName, "2026-03-01", true, "2031-02-28", ""},
		{"the PRC card runs three years", KindPRCPharmacist, "2026-03-01", true, "2029-02-28", ""},
		{"a DOH facility licence: no period is shipped", KindDOHFacilityLTO, "2026-10-14", false, "", "no validity period"},
		{"a DOH primary care facility runs three years", KindDOHPrimaryCare, "2026-10-14", true, "2029-10-13", ""},
		{"a calendar-year licence runs to 31 December", KindMayorsPermit, "2026-10-14", true, "2026-12-31", "could not source"},
		{"a perpetual registration has nothing to work out", KindSECRegistration, "2026-03-01", false, "", "does not expire"},
		{"no issue date, no answer", KindDTIBusinessName, "", false, "", "issue date first"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var issued Date
			if c.issuedOn != "" {
				issued = MustParseDate(c.issuedOn)
			}
			got, found, note := r.SuggestExpiry(c.kind, issued)
			if found != c.wantFound {
				t.Fatalf("found = %v (%s, %q), want %v", found, got, note, c.wantFound)
			}
			if c.wantFound && got.String() != c.want {
				t.Fatalf("suggested %s, want %s", got, c.want)
			}
			if c.noteHas != "" && !strings.Contains(note, c.noteHas) {
				t.Fatalf("note = %q, want it to mention %q", note, c.noteHas)
			}
		})
	}
}

func TestNormaliseRepairsAHandEditedFile(t *testing.T) {
	raw := `{
	  "holder": {"name": "  Botika  ng  Barangay  ", "email": "owner@example.test"},
	  "windows": {"noticeDays": 30, "warnDays": 60, "urgentDays": 90},
	  "closedDayRule": "sideways",
	  "licences": [
	    {"kind": "FDA-LTO", "label": "", "validityMonths": -5, "filingLeadDays": 9999, "feeCentavos": -1,
	     "fileByMonth": 13, "fileByDay": 40, "expiresOn": "2026-12-31"},
	    {"kind": "fda-lto", "label": "a duplicate"},
	    {"kind": "", "label": "no code at all"},
	    {"kind": "mayors-permit", "label": "Mayor's permit", "expiresOn": "0226-12-31"}
	  ]
	}`
	r := New()
	if err := json.Unmarshal([]byte(raw), r); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	r.Normalise()

	if got := r.Holder.Name; got != "Botika ng Barangay" {
		t.Fatalf("the holder's name reads %q, want its spaces collapsed", got)
	}
	if w := r.Windows; w.NoticeDays != 90 || w.UrgentDays != 30 {
		t.Fatalf("the windows were not sorted: %+v", w)
	}
	if r.ClosedDayRule != MoveEarlier {
		t.Fatalf("an unknown closed-day rule became %q, want the safe one", r.ClosedDayRule)
	}
	if len(r.Licences) != 2 {
		t.Fatalf("the register holds %d rows, want the duplicate and the codeless one dropped", len(r.Licences))
	}
	lto, found := r.Find(KindFDALTO)
	if !found {
		t.Fatal("the upper-case code was not lower-cased")
	}
	if lto.Label == "" {
		t.Fatal("a blank label was not filled in from the starting entry")
	}
	if lto.ValidityMonths != 0 || lto.FilingLeadDays != MaxFilingLeadDays || lto.FeeCentavos != 0 {
		t.Fatalf("the out-of-range figures were not clamped: %+v", lto)
	}
	if lto.FileByMonth != 0 || lto.FileByDay != 0 {
		t.Fatalf("an impossible fixed deadline survived: %d-%d", lto.FileByMonth, lto.FileByDay)
	}
	permit, _ := r.Find(KindMayorsPermit)
	if !permit.ExpiresOn.Zero() {
		t.Fatalf("an expiry in the year 226 survived as %s", permit.ExpiresOn)
	}
}

func TestClipTrimsAndStripsControlCharacters(t *testing.T) {
	// Tabs and newlines become spaces; other control characters are dropped
	// outright, because a licence number has no business carrying one.
	if got := clip("  one\ttwo\nthree\x00four  "); got != "one two threefour" {
		t.Fatalf("clip = %q", got)
	}
	long := strings.Repeat("x", MaxTextLen+50)
	if got := clip(long); len([]rune(got)) != MaxTextLen {
		t.Fatalf("clip left %d runes, want %d", len([]rune(got)), MaxTextLen)
	}
}

func TestChecklistTicks(t *testing.T) {
	r := New()
	if _, err := r.AddPreset(KindMayorsPermit); err != nil {
		t.Fatalf("AddPreset: %v", err)
	}
	if err := r.SetChecklistItem(KindMayorsPermit, 0, true); err != nil {
		t.Fatalf("SetChecklistItem: %v", err)
	}
	row := r.Dashboard(Today())[0]
	if row.Ready != 1 || row.ReadyOf < 2 {
		t.Fatalf("readiness = %d of %d, want 1 ticked", row.Ready, row.ReadyOf)
	}
	if err := r.SetChecklistItem(KindMayorsPermit, 999, true); err == nil {
		t.Fatal("a checklist line that does not exist was ticked")
	}
	if err := r.SetChecklistItem("not-on-the-register", 0, true); err == nil {
		t.Fatal("a checklist on a licence that is not there was ticked")
	}
}
