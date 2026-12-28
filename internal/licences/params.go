package licences

// Every figure this tool uses is in this file, and nowhere else.
//
// Read this before you trust a date on the dashboard. A validity period, a
// filing lead time and a fee are set by the authority that issues the licence —
// the FDA by circular, the Department of Health by administrative order, the
// Securities and Exchange Commission by memorandum circular, your city or
// municipality by ordinance — and every one of them is revised. Several of
// them we could not confirm at all, and where that is so this tool ships
// NOTHING rather than a plausible number.
//
// Each figure below says, in its own words, what it is based on. The ones with
// no named instrument behind them are shipped as unverified, are marked
// unverified on the screen and not only here, and they BLOCK: a licence whose
// figures nobody has confirmed is stamped DRAFT on the dashboard and in every
// prepared reminder until the operator ticks it off against the issuing office.
// See Licence.Confirmed in register.go and Status.Draft in status.go.

// ---------- reminder windows ----------

// The renewal alert windows, in days before expiry. Ninety, sixty and thirty
// are this tool's own convention and no authority requires them: ninety days is
// about the point at which a renewal that needs an inspection can still be
// started calmly, sixty is the last comfortable moment, thirty is where it
// starts to hurt. The operator sets their own.
const (
	DefaultNoticeDays = 90
	DefaultWarnDays   = 60
	DefaultUrgentDays = 30
)

// MaxWindowDays caps a window so a mistyped figure cannot swallow the board.
const MaxWindowDays = 3650

// ---------- filing lead times ----------

// DefaultFilingLeadDays is how many days before expiry this tool assumes a
// renewal has to be lodged for the new licence to be in hand before the old
// one lapses. It is a convention and the weakest number in the tool: no
// authority here publishes a processing standard this tool could quote, and
// the real answer depends on the office, the queue and the month. It is zero
// by default — the tool asserts no lead at all — and every licence carries its
// own, editable, figure.
const DefaultFilingLeadDays = 0

// MaxFilingLeadDays caps a lead time at a year, which is already beyond
// anything plausible and catches a slipped digit.
const MaxFilingLeadDays = 365

// ---------- the LGU renewal deadline ----------
//
// Local taxes, fees and charges accrue on the first day of January and are
// payable within the first twenty days of January, or of each subsequent
// quarter — Local Government Code of 1991 (Republic Act No. 7160), sections
// 166 and 167. That is the statutory shape of the mayor's-permit deadline:
// every business permit in the country falls due in the same three weeks.
//
// A sanggunian may extend the deadline for a justifiable reason, and cities do
// so by ordinance in a given year, so the twentieth is a default and not a
// promise. Confirm the date your own city or municipality set for the year.

const (
	// LGUDeadlineMonth is January.
	LGUDeadlineMonth = 1
	// LGUDeadlineDay is the twentieth, the end of the first payment window of
	// section 167.
	LGUDeadlineDay = 20
)

// Section 167 also allows payment by quarterly instalment, each with its own
// first-twenty-days window. This tool tracks one deadline a licence and does
// not model instalments; if you pay quarterly, set the fixed deadline on the
// mayor's-permit row to the quarter you actually pay in.
//
// What being late can cost is NOT a figure this tool holds, because this tool
// prices nothing. Section 168 of the same Act caps it — a surcharge of not more
// than 25 per cent, interest of not more than 2 per cent a month on the unpaid
// amount including the surcharge, for not more than 36 months — and those
// ceilings are quoted on the mayor's-permit starting entry in presets.go, where
// the operator reads them. They are ceilings, not anybody's rate: your own
// revenue code sets what applies to you, at or below them.

// ---------- validity periods we deliberately do not ship ----------
//
// FDA LICENCE TO OPERATE. The Food and Drug Administration issues the LTO
// under the Food and Drug Administration Act of 2009 (Republic Act No. 9711).
// Its validity has been revised more than once and the figures in circulation
// contradict each other — two years initial and five on renewal in one
// account, three and six by enterprise size in another, five and ten in a
// third. We could not establish which is current, so this tool asserts NONE of
// them: FDALTOValidityMonths is zero, the dashboard will not work an expiry
// date out for an LTO, and you enter the dates printed on your own licence.
//
// DOH LICENCE TO OPERATE for a health facility. Issued by the Department of
// Health through its regulatory bureaus for hospitals, clinics, clinical
// laboratories and the rest. The period is set per facility type and we could
// source one type only, the primary care facility below. For every other type
// the tool ships no period and no cycle, and the licence carries whatever you
// enter. Until 22 December 2026 this tool suggested 31 December of the issue
// year for all of them, which ends a three-year clinic licence up to two years
// early; lawupdate.go finds rows still saved that way.
//
// MAYOR'S PERMIT validity. In practice a business permit covers the calendar
// year it was issued for, which is the cadence the tool defaults to, and the
// deadline above is statutory. The validity itself is set by your own
// ordinance; confirm it.

const (
	// FDALTOValidityMonths is zero on purpose. See above.
	FDALTOValidityMonths = 0
	// DOHLTOValidityMonths is zero on purpose. See above.
	DOHLTOValidityMonths = 0
	// DOHPrimaryCareValidityMonths is three years: "The DOH-LTO of PCF shall be
	// valid for three (3) years", DOH Administrative Order No. 2020-0047,
	// section VII.C (signed September 2020, in force 15 days after publication). Checked 22 December 2026:
	// https://law.upd.edu.ph/wp-content/uploads/2020/12/DOH-Administrative-Order-No-2020-0047.pdf
	// It covers primary care facilities only. Do not use it for a laboratory or
	// a hospital.
	DOHPrimaryCareValidityMonths = 36
	// DTIBusinessNameValidityMonths is sixty. A DTI business name registration
	// is commonly stated to run five years from registration, renewable
	// through the Business Name Registration System. We could not source the
	// period to a current issuance, so it ships as unverified and the
	// certificate in your hand wins.
	DTIBusinessNameValidityMonths = 60
)

// ---------- sanity caps ----------

const (
	// MaxValidityMonths caps a validity period at sixty years, longer than any
	// licence here is issued for and short enough to catch a typo.
	MaxValidityMonths = 720
	// MaxTextLen caps every free-text field, so a pasted document cannot bloat
	// the data file.
	MaxTextLen = 500
	// MaxLicences caps the register. A pharmacy or a laboratory holds a
	// handful of licences, not thousands; the cap stops a broken import or a
	// stuck loop filling the disk.
	MaxLicences = 2000
	// MaxHolidays caps the non-working-day calendar at roughly twenty years of
	// Philippine holidays.
	MaxHolidays = 400
	// MaxChecklistItems caps one licence's renewal checklist.
	MaxChecklistItems = 60
	// MaxWorkingDaySpan caps the working-day count at about eleven years, so a
	// slipped year gives a capped figure rather than a hung page.
	MaxWorkingDaySpan = 4000
	// MaxVaultFileBytes caps one document in the vault at 20 MiB, which is
	// ample for a scanned permit and small enough that a stray file cannot
	// fill a laptop.
	MaxVaultFileBytes = 20 << 20
	// MaxVaultDocs caps the vault.
	MaxVaultDocs = 2000
)
