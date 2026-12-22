package licences

import (
	"fmt"
	"strings"
	"unicode"
)

// Authority is the office that issues a licence. Which office it is decides
// almost everything about the renewal: the cadence, the deadline, the lead
// time, the counter you queue at. They are listed in the order the interface
// groups them.
type Authority string

const (
	// FDA is the Food and Drug Administration, which issues the Licence to
	// Operate under the Food and Drug Administration Act of 2009 (Republic Act
	// No. 9711).
	FDA Authority = "FDA"
	// DOH is the Department of Health, which licenses health facilities —
	// hospitals, clinics, clinical laboratories — through its regulatory
	// bureaus.
	DOH Authority = "DOH"
	// DTI is the Department of Trade and Industry, which registers the
	// business name of a sole proprietorship.
	DTI Authority = "DTI"
	// SEC is the Securities and Exchange Commission, which registers
	// corporations and partnerships.
	SEC Authority = "SEC"
	// LGU is the city or municipality, and the barangay inside it: the
	// mayor's permit and the clearances it waits on.
	LGU Authority = "LGU"
	// PRC is the Professional Regulation Commission, whose registration the
	// pharmacist or medical technologist on the premises holds. A facility
	// licence usually depends on one, which is why it is on the list.
	PRC Authority = "PRC"
	// BIR is the Bureau of Internal Revenue.
	BIR Authority = "BIR"
	// OtherAuthority is anything else: a PhilHealth accreditation, a landlord,
	// a professional body, a certification the business chose to hold.
	OtherAuthority Authority = "OTHER"
)

// Label is how an authority is written in the interface.
func (a Authority) Label() string {
	switch a {
	case FDA:
		return "FDA — Food and Drug Administration"
	case DOH:
		return "DOH — Department of Health"
	case DTI:
		return "DTI — Department of Trade and Industry"
	case SEC:
		return "SEC — Securities and Exchange Commission"
	case LGU:
		return "LGU — your city or municipality"
	case PRC:
		return "PRC — Professional Regulation Commission"
	case BIR:
		return "BIR — Bureau of Internal Revenue"
	case OtherAuthority:
		return "Another issuer"
	default:
		return string(a)
	}
}

// AllAuthorities lists the offices in the order the interface shows them.
func AllAuthorities() []Authority {
	return []Authority{FDA, DOH, DTI, SEC, LGU, PRC, BIR, OtherAuthority}
}

// ParseAuthority reads an office code, case-insensitively. A blank one becomes
// OtherAuthority rather than an error, because a licence with no office
// recorded is still a licence worth watching.
func ParseAuthority(raw string) (Authority, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case string(FDA):
		return FDA, nil
	case string(DOH):
		return DOH, nil
	case string(DTI):
		return DTI, nil
	case string(SEC):
		return SEC, nil
	case string(LGU):
		return LGU, nil
	case string(PRC):
		return PRC, nil
	case string(BIR):
		return BIR, nil
	case "", string(OtherAuthority):
		return OtherAuthority, nil
	default:
		return "", fmt.Errorf("%q is not an office this tool knows: use FDA, DOH, DTI, SEC, LGU, PRC, BIR or OTHER", raw)
	}
}

// Cadence is the shape of a licence's renewal cycle, and the reason this tool
// exists: the four authorities on a pharmacy's wall do not run on the same one.
type Cadence string

const (
	// Anniversary means the licence runs for a period from the day it was
	// issued and expires on its own anniversary — an FDA Licence to Operate.
	Anniversary Cadence = "anniversary"
	// CalendarYear means it runs to 31 December whatever month it was issued
	// in, so a licence first issued in October is good for three months. The
	// mayor's permit works this way.
	CalendarYear Cadence = "calendar-year"
	// Perpetual means it does not lapse. A corporation registered under the
	// Revised Corporation Code of the Philippines (Republic Act No. 11232) has
	// perpetual existence unless its articles say otherwise, section 11 — but
	// it still owes the Commission its reportorial filings, and losing a
	// registration happens through those, not through an expiry date.
	Perpetual Cadence = "perpetual"
)

// Label is how a cadence is written in the interface.
func (c Cadence) Label() string {
	switch c {
	case Anniversary:
		return "runs for a period from the date it was issued"
	case CalendarYear:
		return "runs to 31 December of its year"
	case Perpetual:
		return "does not expire"
	default:
		return string(c)
	}
}

// AllCadences lists the cycles in the order the interface shows them.
func AllCadences() []Cadence {
	return []Cadence{Anniversary, CalendarYear, Perpetual}
}

// ParseCadence reads a cadence, defaulting a blank one to the anniversary
// cycle, which is the commonest.
func ParseCadence(raw string) (Cadence, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(Anniversary):
		return Anniversary, nil
	case string(CalendarYear):
		return CalendarYear, nil
	case string(Perpetual):
		return Perpetual, nil
	default:
		return "", fmt.Errorf("%q is not a renewal cycle: use anniversary, calendar-year or perpetual", raw)
	}
}

// Kind identifies one licence within the register. The shipped kinds are the
// ones the tool knows a starting entry for; the operator may add any other
// slug, because no list of licences is ever complete — a city can require
// something nobody else does, and a tracker that refuses to hold it is
// useless.
type Kind string

const (
	KindFDALTO          Kind = "fda-lto"
	KindDOHFacilityLTO  Kind = "doh-facility-lto"
	KindDOHPrimaryCare  Kind = "doh-primary-care-lto"
	KindDTIBusinessName Kind = "dti-business-name"
	KindSECRegistration Kind = "sec-registration"
	KindMayorsPermit    Kind = "mayors-permit"
	KindBarangayClear   Kind = "barangay-clearance"
	KindPRCPharmacist   Kind = "prc-pharmacist"
	KindBIRRegistration Kind = "bir-registration"
)

// ParseKind validates a licence slug. It is deliberately permissive about
// which slugs exist and strict about their shape, because a slug ends up in a
// URL query, a JSON key and a vault index.
func ParseKind(raw string) (Kind, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if slug == "" {
		return "", fmt.Errorf("which licence? a licence needs a short code such as %q", KindFDALTO)
	}
	if len(slug) > 60 {
		return "", fmt.Errorf("the licence code %q is too long: keep it under 60 characters", raw)
	}
	for _, r := range slug {
		if r == '-' || unicode.IsDigit(r) || (r >= 'a' && r <= 'z') {
			continue
		}
		return "", fmt.Errorf("the licence code %q may only use a-z, 0-9 and hyphens", raw)
	}
	return Kind(slug), nil
}

// Basis says where a figure or a rule in this tool came from, so the interface
// can show the difference between something a named instrument fixes and
// something the tool merely assumes.
type Basis string

const (
	// FromStatute means a named law, circular or ordinance says so, and the
	// citation is carried beside it.
	FromStatute Basis = "statute"
	// FromPractice means this is what the offices generally do, but no
	// instrument this tool could find says so. It is shown as unverified and
	// it blocks until the operator confirms it.
	FromPractice Basis = "practice"
	// FromOperator means the operator entered or confirmed it themselves.
	FromOperator Basis = "operator"
	// NotSourced means the tool asserts nothing at all here — see the FDA
	// Licence to Operate validity in params.go. The operator must supply the
	// figure.
	NotSourced Basis = "not-sourced"
)

// Label is how a basis is written in the interface.
func (b Basis) Label() string {
	switch b {
	case FromStatute:
		return "named in law"
	case FromPractice:
		return "common practice — unverified, check with the office"
	case FromOperator:
		return "you entered this"
	case NotSourced:
		return "this tool asserts nothing here — enter what your licence says"
	default:
		return string(b)
	}
}

// Verified reports whether a basis is one the tool will stand behind. Only a
// named instrument and the operator's own confirmation count.
func (b Basis) Verified() bool { return b == FromStatute || b == FromOperator }

// ParseBasis reads a basis, defaulting a blank one to the operator's own, since
// anything arriving without one came from a form they filled in.
func ParseBasis(raw string) (Basis, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(FromStatute):
		return FromStatute, nil
	case string(FromPractice):
		return FromPractice, nil
	case string(NotSourced):
		return NotSourced, nil
	case "", string(FromOperator):
		return FromOperator, nil
	default:
		return "", fmt.Errorf("%q is not a basis: use statute, practice, operator or not-sourced", raw)
	}
}

// clip trims a free-text field and cuts it to the field cap, so no pasted
// paragraph can distort the data file. It cuts on a rune boundary and strips
// control characters, which have no place in a licence number.
func clip(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= MaxTextLen {
		return s
	}
	return string([]rune(s)[:MaxTextLen])
}

// earliestYear and latestYear bound a date the operator types, so a slipped
// digit shows up as an error rather than as a licence that expired in 226.
const (
	earliestYear = 1900
	latestYear   = 2200
)

func boundYear(d Date, what string) error {
	if d.Zero() {
		return nil
	}
	if d.Year < earliestYear || d.Year > latestYear {
		return fmt.Errorf("the %s %s looks like a typing slip — this tool takes years %d to %d", what, d, earliestYear, latestYear)
	}
	return nil
}
