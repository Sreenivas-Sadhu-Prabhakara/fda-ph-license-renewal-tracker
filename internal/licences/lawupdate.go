package licences

import (
	"fmt"
	"strings"
)

// Corrections to what this tool used to ship.
//
// A corrected starting entry does not reach a row somebody already saved, and
// changing that row without asking would move a date they rely on. So a saved
// row that still carries the old figure or the old office is named on the
// dashboard, with the correction behind one button.

// lawUpdatedOn is the day these corrections shipped. A row its owner confirms
// on or after it is theirs, and is not questioned again.
var lawUpdatedOn = Date{Year: 2026, Month: 12, Day: 22}

// DOH health facility licence.
const (
	// dohCycleNoteUntil2026 opened the note this tool shipped before the
	// correction. It is kept so that a saved row can be recognised.
	dohCycleNoteUntil2026 = "A DOH facility licence commonly runs to the end of a calendar year rather than to its own anniversary, which is the cycle this entry defaults to — but we could not source either that cycle or the renewal deadline for your facility type, so both ship as unverified and the row stays DRAFT until you confirm them."

	dohCycleNote = "How long this licence lasts depends on the type of facility, and this tool ships no period for it: type in the date printed on yours. " +
		"A primary care facility licence lasts three years and has its own starting entry."
	// dohOfficeNote is unchanged from before the correction.
	dohOfficeNote = "The requirements, the inspection and the deadline differ by facility type and are administered through the regional office, not nationally. " +
		"Confirm the cycle, the deadline and the fee with the bureau named on your own licence."

	dohPrimaryCareCitation = "DOH Administrative Order No. 2020-0047, section VII.C — three years, primary care facilities only"
)

// Barangay clearance. Section 152 of RA 7160 still requires it; since the Ease
// of Doing Business Act (Republic Act No. 11032, section 11(f), 2018) it is
// applied for, issued and paid at the city or municipality. PhilHealth's copy
// of the official primer:
// https://www.philhealth.gov.ph/arta/eodb/EODB_PrimerRA11032.pdf
const (
	barangayOffice    = "City or municipal hall — the business permits office, together with the mayor's permit"
	barangayWhereNote = "Under the Ease of Doing Business Act (Republic Act No. 11032, 2018) you apply and pay for it at the city or town hall together with the business permit, not at the barangay."
	barangayPayLine   = "Apply and pay for it at the city or town hall, and keep the receipt"
	barangayHandIn    = "Do it in the same visit as the business permit renewal"
	barangayCitation  = "Local Government Code of 1991 (Republic Act No. 7160), section 152 — no city or municipality may issue a business permit without this clearance; Republic Act No. 11032, section 11(f) — it is applied for at the city or municipality"

	barangayOfficeUntil2026    = "The barangay where the establishment is located"
	barangayWhereNoteUntil2026 = "The fee, the documents and the validity cycle are the barangay's own."
	barangayPayLineUntil2026   = "Pay the barangay fee and keep the receipt"
	barangayHandInUntil2026    = "Hand the clearance in with the business permit renewal"
	barangayCitationUntil2026  = "Local Government Code of 1991 (Republic Act No. 7160), section 152 — no city or municipality may issue a business permit without a clearance from the barangay where the business is located"
)

// LawAction is one correction the operator can take with one press.
type LawAction struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// LawUpdate names what is out of date on a saved row, since when, and what the
// operator can do about it.
type LawUpdate struct {
	Text    string      `json:"text"`
	Actions []LawAction `json:"actions"`
}

const (
	takePrimaryCare = "doh-primary-care"
	takeOtherType   = "doh-other-type"
	takeThreeYears  = "doh-three-year-date"
	takeCityHall    = "barangay-city-hall"
)

// LawUpdate reports whether a saved row still carries something this tool used
// to ship and has corrected, or nil.
func (l Licence) LawUpdate() *LawUpdate {
	if l.Confirmed && !l.ConfirmedOn.Before(lawUpdatedOn) {
		return nil
	}
	const keep = " If the office has told you this row is right, tick the confirmation under Why (untick it first if it is ticked) and this message goes away."
	workedOut := !l.IssuedOn.Zero() && l.ExpiresOn == EndOfYear(l.IssuedOn)

	switch l.Kind {
	case KindDOHFacilityLTO, KindDOHPrimaryCare:
		oldNote := strings.Contains(l.Note, dohCycleNoteUntil2026)
		if oldNote || (l.Cadence == CalendarYear && l.ValidityBasis == FromPractice) {
			text := "Until 22 December 2026 this tool suggested that every DOH facility licence ends on 31 December of the year it was issued. That is not right for every type: a primary care facility licence lasts three years (DOH Administrative Order No. 2020-0047, 2020)."
			if workedOut {
				text += fmt.Sprintf(" This row says it expires on %s, which may have come from that suggestion. Compare it with the date printed on the licence.", l.ExpiresOn)
			}
			return &LawUpdate{Text: text + keep, Actions: []LawAction{
				{takePrimaryCare, "It is a primary care facility: use 3 years"},
				{takeOtherType, "It is another type: remove the 31 December cycle"},
			}}
		}
		if by := ExpiryFrom(l.IssuedOn, DOHPrimaryCareValidityMonths); workedOut && l.ValidityBasis == FromStatute &&
			l.ValidityMonths == DOHPrimaryCareValidityMonths && by != l.ExpiresOn {
			return &LawUpdate{
				Text:    fmt.Sprintf("This row still says it expires on %s. Three years from its issue date, %s, is %s. The date printed on the licence decides: check it before you change this.", l.ExpiresOn, l.IssuedOn, by) + keep,
				Actions: []LawAction{{takeThreeYears, fmt.Sprintf("The licence says %s: use it", by)}},
			}
		}
		if l.oldDOHExpiry() {
			return &LawUpdate{
				Text:    fmt.Sprintf("This row still says it expires on %s, 31 December of its issue year, which this tool suggested for every DOH facility licence until 22 December 2026. Type the date printed on the licence under Edit.", l.ExpiresOn) + keep,
				Actions: []LawAction{},
			}
		}
	case KindBarangayClear:
		if l.Office == barangayOfficeUntil2026 || strings.Contains(l.Note, barangayWhereNoteUntil2026) {
			return &LawUpdate{
				Text:    "This row still sends you to the barangay for the clearance. Under the Ease of Doing Business Act (Republic Act No. 11032, 2018) you apply and pay for it at the city or town hall together with the business permit. The clearance itself is still required.",
				Actions: []LawAction{{takeCityHall, "Use the city or town hall on this row"}},
			}
		}
	}
	return nil
}

// oldDOHExpiry is a DOH facility row whose cycle was corrected but which still
// ends on the 31 December the old cycle worked out. Until the operator types
// the printed date or confirms the row, that date is a guess, not theirs.
func (l Licence) oldDOHExpiry() bool {
	return l.Kind == KindDOHFacilityLTO && l.Cadence != CalendarYear && !l.IssuedOn.Zero() &&
		l.IssuedOn.Before(lawUpdatedOn) && l.ExpiresOn == EndOfYear(l.IssuedOn)
}

// TakeLawUpdate applies one correction to a saved row. It replaces only the
// words and figures this tool shipped: a date, a number, a tick or a note the
// operator typed stays, except the one expiry date they press a button to
// change.
func (r *Register) TakeLawUpdate(kind Kind, code string) (Licence, error) {
	l, err := r.at(kind)
	if err != nil {
		return Licence{}, err
	}
	offered := false
	if update := l.LawUpdate(); update != nil {
		for _, a := range update.Actions {
			offered = offered || a.Code == code
		}
	}
	if !offered {
		return Licence{}, fmt.Errorf("%s has no such correction waiting — reload the page", l.Label)
	}
	swap := func(field *string, was, now string) {
		if *field == clip(was) {
			*field = clip(now)
		}
	}
	switch code {
	case takePrimaryCare, takeOtherType:
		if l.Cadence == CalendarYear {
			l.Cadence, l.ValidityMonths, l.ValidityBasis = Anniversary, DOHLTOValidityMonths, NotSourced
		}
		first, whole := dohCycleNote, dohCycleNote+" "+dohOfficeNote
		if code == takePrimaryCare {
			preset, _ := PresetFor(KindDOHPrimaryCare)
			l.Cadence, l.ValidityMonths, l.ValidityBasis = Anniversary, DOHPrimaryCareValidityMonths, FromStatute
			l.Citation = preset.Citation
			first, whole = preset.Note, preset.Note
		}
		swap(&l.Note, dohCycleNoteUntil2026+" "+dohOfficeNote, whole)
		l.Note = clip(strings.Replace(l.Note, dohCycleNoteUntil2026, first, 1))
	case takeThreeYears:
		l.ExpiresOn = ExpiryFrom(l.IssuedOn, l.ValidityMonths)
	case takeCityHall:
		swap(&l.Office, barangayOfficeUntil2026, barangayOffice)
		swap(&l.Citation, barangayCitationUntil2026, barangayCitation)
		l.Note = clip(strings.Replace(l.Note, barangayWhereNoteUntil2026, barangayWhereNote, 1))
		for i := range l.Checklist {
			swap(&l.Checklist[i].Text, barangayPayLineUntil2026, barangayPayLine)
			swap(&l.Checklist[i].Text, barangayHandInUntil2026, barangayHandIn)
		}
	}
	return *l, nil
}
