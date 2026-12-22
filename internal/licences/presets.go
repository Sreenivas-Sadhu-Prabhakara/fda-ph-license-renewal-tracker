package licences

// The shipped starting entries.
//
// A starting entry is a list, not an authority. Every one of them names the
// office that issues the licence and says in its own note how much of it this
// tool could source and how much it could not. The operator adds the entries
// that apply to their establishment, deletes the ones that do not, and types
// in every date from the paper in front of them.
//
// Two things are deliberately missing from every entry: a fee, and a validity
// period the tool could not source. No fee is shipped anywhere in this tool,
// because an FDA fee is set by circular, a DOH fee by administrative order and
// a mayor's permit by your own city's ordinance against your own declared
// gross receipts — a national figure does not exist. And where a period is in
// dispute, the entry carries nothing at all rather than the most popular
// guess.

// Preset is one shipped starting entry.
type Preset struct {
	Kind      Kind      `json:"kind"`
	Authority Authority `json:"authority"`
	Label     string    `json:"label"`
	Office    string    `json:"office"`
	AppliesTo string    `json:"appliesTo"`

	Cadence Cadence `json:"cadence"`
	// ValidityMonths is the period, or nought where shipping one would be a
	// guess. Nought means the tool will not work an expiry date out for this
	// licence: enter the date printed on the paper.
	ValidityMonths int `json:"validityMonths"`
	FilingLeadDays int `json:"filingLeadDays"`
	FileByMonth    int `json:"fileByMonth"`
	FileByDay      int `json:"fileByDay"`

	ValidityBasis Basis  `json:"validityBasis"`
	DeadlineBasis Basis  `json:"deadlineBasis"`
	Citation      string `json:"citation"`

	Checklist []string `json:"checklist"`
	Note      string   `json:"note"`
}

// ToLicence turns a starting entry into a register row with no dates on it.
func (p Preset) ToLicence() Licence {
	checklist := make([]ChecklistItem, 0, len(p.Checklist))
	for _, text := range p.Checklist {
		checklist = append(checklist, ChecklistItem{Text: text})
	}
	return Licence{
		Kind:           p.Kind,
		Authority:      p.Authority,
		Label:          p.Label,
		Office:         p.Office,
		Cadence:        p.Cadence,
		ValidityMonths: p.ValidityMonths,
		FilingLeadDays: p.FilingLeadDays,
		FileByMonth:    p.FileByMonth,
		FileByDay:      p.FileByDay,
		ValidityBasis:  p.ValidityBasis,
		DeadlineBasis:  p.DeadlineBasis,
		FeeBasis:       FromOperator,
		Citation:       p.Citation,
		Checklist:      checklist,
		Note:           p.Note,
		VaultDocs:      []string{},
		History:        []Period{},
		FromPreset:     true,
	}
}

// AllPresets is the starting list, in the order the interface shows it: the
// health regulators first, then the registrations the business itself rests
// on, then the city.
func AllPresets() []Preset {
	return []Preset{
		{
			Kind:      KindFDALTO,
			Authority: FDA,
			Label:     "FDA Licence to Operate (LTO)",
			Office:    "Food and Drug Administration — the centre that regulates your product line",
			AppliesTo: "Any establishment that manufactures, imports, exports, distributes, wholesales or retails a health product: a drugstore or community pharmacy, a drug distributor, a medical device dealer, a food or cosmetic establishment.",
			Cadence:   Anniversary,
			// Nought on purpose. See params.go: the figures in circulation for
			// the LTO's validity contradict each other and we could not
			// establish which is current.
			ValidityMonths: FDALTOValidityMonths,
			ValidityBasis:  NotSourced,
			DeadlineBasis:  NotSourced,
			Citation:       "Food and Drug Administration Act of 2009 (Republic Act No. 9711)",
			Note: "The FDA issues the Licence to Operate under the Food and Drug Administration Act of 2009 (Republic Act No. 9711). " +
				"THIS TOOL SHIPS NO VALIDITY PERIOD FOR IT. The periods in circulation disagree — two years then five, three then six by enterprise size, five then ten — and we could not confirm which is current, so the tool asserts none of them and will not work an expiry date out for you. " +
				"Type in the validity dates printed on your own LTO, and the lead time your renewal actually needs, then confirm the row. " +
				"An LTO renewal lodged late is treated differently from one lodged on time by the FDA's own rules; ask the centre that regulates your line what applies to you before you rely on any date here.",
			Checklist: []string{
				"Check which FDA centre regulates the product line this LTO covers",
				"Confirm the current validity period and renewal window with that centre — this tool asserts none",
				"Registered pharmacist's or qualified person's details still current",
				"Proof of the establishment's registration: DTI certificate or SEC articles",
				"Current mayor's permit for the same address",
				"Risk management or quality documents the centre asks of your category",
				"Pay the fee the centre assesses and keep the order of payment and the receipt",
				"Record the new LTO number and its validity dates the day it is granted",
			},
		},
		{
			Kind:      KindDOHFacilityLTO,
			Authority: DOH,
			Label:     "DOH Licence to Operate — health facility",
			Office:    "Department of Health — the regulatory bureau for your facility type, through its regional office",
			AppliesTo: "A hospital, infirmary, birthing home, dialysis centre, clinical laboratory, drug-testing laboratory or other health facility the Department licenses. A primary care clinic has its own entry.",
			Cadence:   Anniversary,
			// Nought on purpose: the period differs by facility type.
			ValidityMonths: DOHLTOValidityMonths,
			ValidityBasis:  NotSourced,
			DeadlineBasis:  NotSourced,
			Citation:       "A clinical laboratory is regulated under Republic Act No. 4688; other facility types have their own issuances — check which applies to yours",
			Note:           dohCycleNote + " " + dohOfficeNote,
			Checklist: []string{
				"Confirm with the regional office which bureau licenses your facility type",
				"Confirm the validity cycle and the renewal deadline — this tool asserts neither",
				"Self-assessment or compliance return the bureau asks for",
				"Personnel records: the registered professionals the facility type requires",
				"Equipment calibration and maintenance records",
				"Current mayor's permit and fire safety inspection certificate",
				"Pay the assessed fee and keep the receipt",
				"Record the new licence number and its validity dates the day it is granted",
			},
		},
		{
			Kind:           KindDOHPrimaryCare,
			Authority:      DOH,
			Label:          "DOH Licence to Operate — primary care facility",
			Office:         "Department of Health — the Regulation, Licensing and Enforcement Division of your Center for Health Development",
			AppliesTo:      "A primary care clinic or other primary care facility licensed under DOH Administrative Order No. 2020-0047. A clinical laboratory, birthing home or hospital uses the general DOH entry instead.",
			Cadence:        Anniversary,
			ValidityMonths: DOHPrimaryCareValidityMonths,
			ValidityBasis:  FromStatute,
			DeadlineBasis:  NotSourced,
			Citation:       dohPrimaryCareCitation,
			Note: "This licence is valid for three years under DOH Administrative Order No. 2020-0047, section VII.C. The date printed on the licence wins over the date worked out here. " +
				"Renewals follow the yearly cut-off dates of Administrative Order No. 2019-0004. This tool does not print those dates: ask your Center for Health Development for this year's.",
			Checklist: []string{
				"Compare the valid-until date on the licence with the date on this row",
				"Ask your Center for Health Development for this year's cut-off date for renewals",
				"Self-assessment against the licensing standards for primary care facilities",
				"Agreements with the licensed laboratory, pharmacy or X-ray service you send patients to, still valid",
				"Pay the assessed fee and keep the receipt",
				"Record the new licence number and its validity dates the day it is granted",
			},
		},
		{
			Kind:      KindPRCPharmacist,
			Authority: PRC,
			Label:     "Registered pharmacist — PRC registration",
			Office:    "Professional Regulation Commission",
			AppliesTo: "The pharmacist in whose name the pharmacy operates, and any other PRC-registered professional the establishment's licence depends on.",
			Cadence:   Anniversary,
			// Three years is the commonly stated renewal cycle for a PRC
			// professional identification card. We could not source it to a
			// current issuance, so it ships as practice and blocks.
			ValidityMonths: 36,
			ValidityBasis:  FromPractice,
			DeadlineBasis:  NotSourced,
			Citation:       "A pharmacy operates under a registered pharmacist — Philippine Pharmacy Act (Republic Act No. 10918)",
			Note: "This row is on the list because a facility licence usually depends on a person's registration, and a lapsed professional registration can cost the establishment its own licence. " +
				"The three-year cycle is what a PRC professional identification card is commonly said to run for; we could not source it to a current issuance, so the row ships as unverified. The date on the card wins. " +
				"Continuing professional development units are a condition of renewal and are not tracked here.",
			Checklist: []string{
				"Check the expiry on the professional identification card itself",
				"Continuing professional development units for the cycle",
				"Renew through the PRC and keep the new card with the establishment's licence file",
				"Tell the FDA or DOH if the pharmacist or qualified person on the licence has changed",
			},
		},
		{
			Kind:           KindDTIBusinessName,
			Authority:      DTI,
			Label:          "DTI business name registration",
			Office:         "Department of Trade and Industry — Business Name Registration System",
			AppliesTo:      "A sole proprietorship trading under a name other than the owner's own. A corporation or partnership registers with the SEC instead.",
			Cadence:        Anniversary,
			ValidityMonths: DTIBusinessNameValidityMonths,
			ValidityBasis:  FromPractice,
			DeadlineBasis:  NotSourced,
			Citation:       "Act No. 3883, the Business Name Law, as amended",
			Note: "A business name registration is commonly stated to run five years from registration and to be renewable through the Business Name Registration System. We could not source that period to a current issuance, so it ships as unverified and the certificate in your hand wins. " +
				"Losing the business name registration matters beyond itself: the FDA and the city hall both ask for it, so a lapse here can hold up two other renewals.",
			Checklist: []string{
				"Check the validity dates on the business name certificate itself",
				"Confirm the territorial scope still matches where you trade",
				"Renew through the Business Name Registration System and save the new certificate",
				"Give the new certificate to any office that holds a copy of the old one",
			},
		},
		{
			Kind:          KindSECRegistration,
			Authority:     SEC,
			Label:         "SEC registration — corporation or partnership",
			Office:        "Securities and Exchange Commission",
			AppliesTo:     "A corporation, a one person corporation or a partnership. A sole proprietorship registers its business name with the DTI instead.",
			Cadence:       Perpetual,
			ValidityBasis: FromStatute,
			DeadlineBasis: FromStatute,
			Citation:      "Revised Corporation Code of the Philippines (Republic Act No. 11232), section 11 — perpetual existence",
			Note: "A corporation registered under the Revised Corporation Code of the Philippines (Republic Act No. 11232) has perpetual existence unless its articles of incorporation provide otherwise, section 11. So this row sits on the dashboard as one that does not expire. " +
				"That is NOT the same as nothing being due: a corporation still owes the Commission its reportorial filings, and a registration is lost through those rather than through an expiry date. This tool watches expiry dates and does not track filings — keep them in your accounting calendar, not here. " +
				"If your articles do fix a term, clear the no-expiry cycle and enter that date.",
			Checklist: []string{
				"Confirm the company's status with the Commission",
				"Check whether the articles fix a term rather than perpetual existence",
				"Keep the reportorial filings in your accounting calendar — they are not tracked here",
			},
		},
		{
			Kind:      KindBarangayClear,
			Authority: LGU,
			Label:     "Barangay clearance",
			Office:    barangayOffice,
			AppliesTo: "Every establishment, applied for together with the mayor's permit.",
			Cadence:   CalendarYear,
			// The clearance is statutory; its validity cycle is local practice.
			ValidityBasis: FromPractice,
			DeadlineBasis: FromStatute,
			FileByMonth:   LGUDeadlineMonth,
			FileByDay:     LGUDeadlineDay,
			Citation:      barangayCitation,
			Note: barangayWhereNote + " It is still required: section 152 of the Local Government Code (Republic Act No. 7160) lets no city or municipality issue the business permit without it. " +
				"The January deadline on this row is carried over from that permit; confirm it with your city or town hall.",
			Checklist: []string{
				"Previous year's barangay clearance",
				"Proof of the premises: lease or title",
				barangayPayLine,
				barangayHandIn,
			},
		},
		{
			Kind:          KindMayorsPermit,
			Authority:     LGU,
			Label:         "Mayor's permit (business permit)",
			Office:        "City or municipal Business Permits and Licensing Office",
			AppliesTo:     "Every establishment, per location. A second branch is a second permit on its own dates.",
			Cadence:       CalendarYear,
			ValidityBasis: FromPractice,
			DeadlineBasis: FromStatute,
			FileByMonth:   LGUDeadlineMonth,
			FileByDay:     LGUDeadlineDay,
			Citation:      "Local Government Code of 1991 (Republic Act No. 7160), sections 166 and 167 — local taxes, fees and charges accrue on the first day of January and are payable within the first twenty days of January or of each subsequent quarter",
			Note: "The deadline on this row is statutory: under sections 166 and 167 of the Local Government Code of 1991 (Republic Act No. 7160), local taxes, fees and charges accrue on 1 January and are payable within the first twenty days of January, or of each subsequent quarter if you pay by instalment. " +
				"A sanggunian may extend the deadline for a justifiable reason and cities do so by ordinance in a given year, so confirm the date your own city set. " +
				"Note what the two dates mean together: the permit itself runs out on 31 December and the payment window closes on 20 January, so there is a gap in which the old permit has lapsed and the new one is not yet paid for. This tool shows the licence as lapsed in that gap, because it is. Whether your city lets you operate during it is for the city to say, and the tool does not say it for them. " +
				"Section 168 of the same Act caps what being late can cost: a surcharge of not more than 25 per cent of the amount unpaid, plus interest of not more than 2 per cent a month on the unpaid amount including the surcharge, for not more than 36 months. Those are ceilings, not your rate.",
			Checklist: []string{
				"Barangay clearance for the year — section 152 requires it before the permit",
				"Fire safety inspection certificate",
				"Sworn declaration of the previous year's gross receipts",
				"Current DTI or SEC registration",
				"Lease contract or proof of ownership of the premises",
				"Community tax certificate",
				"Pay the assessed business tax and fees, and keep the official receipt",
				"Collect the permit and the plate, and display them",
			},
		},
		{
			Kind:          KindBIRRegistration,
			Authority:     BIR,
			Label:         "BIR certificate of registration",
			Office:        "Bureau of Internal Revenue — your revenue district office",
			AppliesTo:     "Every registered business.",
			Cadence:       Perpetual,
			ValidityBasis: FromStatute,
			DeadlineBasis: FromStatute,
			Citation:      "The annual registration fee was removed by the Ease of Paying Taxes Act (Republic Act No. 11976)",
			Note: "The certificate of registration itself does not expire, so this sits on the dashboard as a row that does not lapse. " +
				"The ₱500 annual registration fee, and the January filing that went with it, were removed by the Ease of Paying Taxes Act (Republic Act No. 11976). A certificate printed before that still shows the fee and stays valid; replacing it is optional. " +
				"What can actually be lost here is lost through returns and filings, not through a date, and this tool does not track them.",
			Checklist: []string{
				"Confirm the registered line of business still matches what you do",
				"Confirm the registered address matches the premises on your other licences",
				"Keep returns and filings in your accounting calendar — they are not tracked here",
			},
		},
	}
}

// PresetFor finds one starting entry by its code.
func PresetFor(kind Kind) (Preset, bool) {
	for _, p := range AllPresets() {
		if p.Kind == kind {
			return p, true
		}
	}
	return Preset{}, false
}
