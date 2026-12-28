package licences

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Period is one issued term of a licence, kept after it has been renewed so the
// operator can see what the licence used to say. A renewal appends the term it
// replaced; nothing else writes here and nothing rewrites it.
type Period struct {
	Number       string `json:"number"`
	IssuedOn     Date   `json:"issuedOn"`
	ExpiresOn    Date   `json:"expiresOn"`
	SupersededOn Date   `json:"supersededOn"`
}

// Filing is a renewal that has been lodged and not yet granted — the state
// every one of these licences spends weeks in, and the state a plain expiry
// date cannot express.
//
// It never makes a licence valid. Whether an establishment may keep operating
// on a lodged application is for the issuing office to say, and this tool
// refuses to say it for them.
type Filing struct {
	FiledOn   Date   `json:"filedOn"`
	Reference string `json:"reference"`
	Note      string `json:"note"`
}

// ChecklistItem is one line of a renewal checklist: a document to gather, an
// inspection to pass, a fee to pay.
type ChecklistItem struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Licence is one row of the register: one licence, from one office, on one
// cycle.
type Licence struct {
	Kind      Kind      `json:"kind"`
	Authority Authority `json:"authority"`
	Label     string    `json:"label"`
	// Office is the particular bureau, centre or city hall — "FDA Center for
	// Drug Regulation and Research", "Quezon City Business Permits and
	// Licensing Office". The authority says which counter; this says which
	// desk.
	Office string `json:"office"`
	Number string `json:"number"`

	IssuedOn  Date `json:"issuedOn"`
	ExpiresOn Date `json:"expiresOn"`

	Cadence Cadence `json:"cadence"`
	// ValidityMonths is used only by the anniversary cadence, to work an
	// expiry out from an issue date. Nought means the tool will not work one
	// out — see the FDA Licence to Operate in params.go, where shipping a
	// period would be a guess.
	ValidityMonths int `json:"validityMonths"`
	// FilingLeadDays is how many days before expiry the renewal has to be
	// lodged. Nought means the tool assumes no lead at all.
	FilingLeadDays int `json:"filingLeadDays"`
	// FileByMonth and FileByDay are a fixed annual deadline that is not the
	// expiry date — 20 January for a mayor's permit, under section 167 of the
	// Local Government Code of 1991. Nought for neither.
	FileByMonth int `json:"fileByMonth"`
	FileByDay   int `json:"fileByDay"`

	// FeeCentavos is the renewal fee in CENTAVOS, never pesos and never a
	// float. Nought where the operator has not been assessed yet.
	FeeCentavos Centavos `json:"feeCentavos"`

	// Where each figure came from. A basis that is not statute or the
	// operator's own makes the row a draft until they confirm it.
	ValidityBasis Basis `json:"validityBasis"`
	DeadlineBasis Basis `json:"deadlineBasis"`
	FeeBasis      Basis `json:"feeBasis"`
	// Citation is the instrument behind the cadence and the deadline, where
	// there is one — "Republic Act No. 7160, s. 167".
	Citation string `json:"citation"`

	// Confirmed is the operator ticking off that they have checked this row's
	// period, deadline and fee against the issuing office. Until they do, a
	// row relying on an unsourced figure is stamped DRAFT everywhere it
	// appears, and no reminder prepared from it pretends otherwise.
	Confirmed     bool   `json:"confirmed"`
	ConfirmedOn   Date   `json:"confirmedOn"`
	ConfirmedNote string `json:"confirmedNote"`

	Filing    *Filing         `json:"filing"`
	History   []Period        `json:"history"`
	Checklist []ChecklistItem `json:"checklist"`
	Note      string          `json:"note"`

	// VaultDocs are the ids of documents in the local vault that belong to
	// this licence. The licence number is never part of a vault filename.
	VaultDocs []string `json:"vaultDocs"`

	// FromPreset records that the row started as a shipped starting entry.
	FromPreset bool `json:"fromPreset"`
}

// Holder is whose licences these are. It is only ever shown back to the
// operator and nothing about it leaves the machine.
type Holder struct {
	Name string `json:"name"`
	// Kind of establishment in the operator's own words: "community pharmacy",
	// "clinical laboratory", "primary care clinic".
	Establishment string `json:"establishment"`
	// LGU is the city or municipality whose ordinance sets the mayor's-permit
	// figures on this dashboard — worth writing down, because the answer to
	// "what is my deadline this year" is always "ask them".
	LGU string `json:"lgu"`
	// Email and Mobile are where the prepared reminders are addressed. They
	// are used to build a mailto: or sms: link the operator taps themselves.
	// This tool sends nothing.
	Email  string `json:"email"`
	Mobile string `json:"mobile"`
}

// Register is the whole data file.
type Register struct {
	Holder        Holder        `json:"holder"`
	Windows       Windows       `json:"windows"`
	Calendar      Calendar      `json:"calendar"`
	ClosedDayRule ClosedDayRule `json:"closedDayRule"`
	Licences      []Licence     `json:"licences"`
	Reminders     []Reminder    `json:"reminders"`
	Vault         []VaultDoc    `json:"vault"`
}

// New starts an empty register with the default windows and calendar.
func New() *Register {
	return &Register{
		Windows:       DefaultWindows(),
		Calendar:      DefaultCalendar(),
		ClosedDayRule: MoveEarlier,
		Licences:      []Licence{},
		Reminders:     []Reminder{},
		Vault:         []VaultDoc{},
	}
}

// Normalise tidies a register loaded from disk: a data file somebody edited by
// hand is still a data file, and the tool has to cope with one.
func (r *Register) Normalise() {
	r.Windows = r.Windows.Normalise()
	r.Calendar = r.Calendar.Normalise()
	if r.ClosedDayRule != MoveLater {
		r.ClosedDayRule = MoveEarlier
	}
	r.Holder.Name = clip(r.Holder.Name)
	r.Holder.Establishment = clip(r.Holder.Establishment)
	r.Holder.LGU = clip(r.Holder.LGU)
	r.Holder.Email = clip(r.Holder.Email)
	r.Holder.Mobile = clip(r.Holder.Mobile)

	kept := make([]Licence, 0, len(r.Licences))
	seen := make(map[Kind]bool, len(r.Licences))
	for _, l := range r.Licences {
		l.canonicalise()
		l.clamp()
		if l.Kind == "" || seen[l.Kind] {
			continue
		}
		seen[l.Kind] = true
		kept = append(kept, l)
		if len(kept) >= MaxLicences {
			break
		}
	}
	r.Licences = kept
	r.sortLicences()

	r.normaliseVault()
	r.normaliseReminders()
}

// canonicalise tidies one licence without losing anything the operator meant.
// It never changes a date, a flag or a figure, so it is safe on the way in from
// a form.
func (l *Licence) canonicalise() {
	l.Kind = Kind(strings.ToLower(strings.TrimSpace(string(l.Kind))))
	l.Label = clip(l.Label)
	l.Office = clip(l.Office)
	l.Number = clip(l.Number)
	l.Note = clip(l.Note)
	l.Citation = clip(l.Citation)
	l.ConfirmedNote = clip(l.ConfirmedNote)
	if l.Authority == "" {
		l.Authority = OtherAuthority
	}
	if l.Cadence == "" {
		l.Cadence = Anniversary
	}
	if l.ValidityBasis == "" {
		l.ValidityBasis = FromOperator
	}
	if l.DeadlineBasis == "" {
		l.DeadlineBasis = FromOperator
	}
	if l.FeeBasis == "" {
		l.FeeBasis = FromOperator
	}
	if l.Label == "" {
		if preset, ok := PresetFor(l.Kind); ok {
			l.Label = preset.Label
		} else {
			l.Label = string(l.Kind)
		}
	}
	for i := range l.Checklist {
		l.Checklist[i].Text = clip(l.Checklist[i].Text)
	}
	if l.Filing != nil {
		l.Filing.Reference = clip(l.Filing.Reference)
		l.Filing.Note = clip(l.Filing.Note)
		if l.Filing.FiledOn.Zero() {
			l.Filing = nil
		}
	}
	docs := make([]string, 0, len(l.VaultDocs))
	seen := map[string]bool{}
	for _, id := range l.VaultDocs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		docs = append(docs, id)
	}
	l.VaultDocs = docs
}

// clamp is the lossy half: it forces a figure into range and resolves a
// contradiction by picking one side. It belongs only on the load path, where a
// hand-edited file has to be made usable and dropping the row would lose the
// operator's register. A licence arriving from a form is refused instead, so
// the operator is told rather than overruled.
func (l *Licence) clamp() {
	if l.Cadence == Perpetual {
		l.ExpiresOn = Date{}
	}
	if l.ValidityMonths < 0 {
		l.ValidityMonths = 0
	}
	if l.ValidityMonths > MaxValidityMonths {
		l.ValidityMonths = MaxValidityMonths
	}
	if l.FilingLeadDays < 0 {
		l.FilingLeadDays = 0
	}
	if l.FilingLeadDays > MaxFilingLeadDays {
		l.FilingLeadDays = MaxFilingLeadDays
	}
	if l.FileByMonth < 1 || l.FileByMonth > 12 || l.FileByDay < 1 || l.FileByDay > 31 {
		l.FileByMonth, l.FileByDay = 0, 0
	}
	if l.FeeCentavos < 0 || int64(l.FeeCentavos) > MaxCentavos {
		l.FeeCentavos = 0
	}
	if len(l.Checklist) > MaxChecklistItems {
		l.Checklist = l.Checklist[:MaxChecklistItems]
	}
	if boundYear(l.IssuedOn, "issue date") != nil {
		l.IssuedOn = Date{}
	}
	if boundYear(l.ExpiresOn, "expiry date") != nil {
		l.ExpiresOn = Date{}
	}
}

// Validate checks a licence the operator is trying to save. It refuses rather
// than repairs, because a form somebody is looking at should tell them what is
// wrong instead of quietly changing it.
func (l Licence) Validate() error {
	if _, err := ParseKind(string(l.Kind)); err != nil {
		return err
	}
	if _, err := ParseAuthority(string(l.Authority)); err != nil {
		return err
	}
	if _, err := ParseCadence(string(l.Cadence)); err != nil {
		return err
	}
	for _, b := range []Basis{l.ValidityBasis, l.DeadlineBasis, l.FeeBasis} {
		if _, err := ParseBasis(string(b)); err != nil {
			return err
		}
	}
	if strings.TrimSpace(l.Label) == "" {
		return fmt.Errorf("the licence needs a name — what does the paper call it?")
	}
	if l.Cadence == Perpetual && !l.ExpiresOn.Zero() {
		return fmt.Errorf("%s cannot both never expire and expire on %s — clear one of the two", l.Label, l.ExpiresOn)
	}
	if err := boundYear(l.IssuedOn, "issue date"); err != nil {
		return err
	}
	if err := boundYear(l.ExpiresOn, "expiry date"); err != nil {
		return err
	}
	if !l.IssuedOn.Zero() && !l.ExpiresOn.Zero() && l.ExpiresOn.Before(l.IssuedOn) {
		return fmt.Errorf("%s cannot expire on %s, before it was issued on %s", l.Label, l.ExpiresOn, l.IssuedOn)
	}
	if l.ValidityMonths < 0 || l.ValidityMonths > MaxValidityMonths {
		return fmt.Errorf("a validity of %d months is not a period this tool will take: use 0 to %d", l.ValidityMonths, MaxValidityMonths)
	}
	if l.FilingLeadDays < 0 || l.FilingLeadDays > MaxFilingLeadDays {
		return fmt.Errorf("a filing lead of %d days is not one this tool will take: use 0 to %d", l.FilingLeadDays, MaxFilingLeadDays)
	}
	if (l.FileByMonth == 0) != (l.FileByDay == 0) {
		return fmt.Errorf("a fixed filing deadline needs both a month and a day, or neither")
	}
	if l.FileByMonth != 0 && (l.FileByMonth < 1 || l.FileByMonth > 12 || l.FileByDay < 1 || l.FileByDay > 31) {
		return fmt.Errorf("%d-%d is not a date in the year for a filing deadline", l.FileByMonth, l.FileByDay)
	}
	if l.FeeCentavos < 0 {
		return fmt.Errorf("a fee cannot be negative")
	}
	if int64(l.FeeCentavos) > MaxCentavos {
		return fmt.Errorf("a fee of ₱%s is larger than this tool will take", l.FeeCentavos.Pesos())
	}
	if len(l.Checklist) > MaxChecklistItems {
		return fmt.Errorf("%d checklist lines is more than this tool keeps: the limit is %d", len(l.Checklist), MaxChecklistItems)
	}
	if l.Filing != nil {
		if err := boundYear(l.Filing.FiledOn, "filing date"); err != nil {
			return err
		}
	}
	return nil
}

// CadenceNote says, in one sentence, how this licence's cycle works and what
// that claim rests on.
func (l Licence) CadenceNote() string {
	cite := ""
	if l.Citation != "" {
		cite = " — " + l.Citation
	}
	switch l.Cadence {
	case Perpetual:
		return "This registration does not expire" + cite + ". It can still be lost through the filings it owes, which are not expiry dates and are not tracked here."
	case CalendarYear:
		return "This licence runs to 31 December of its year rather than to its own anniversary, so one first issued in October covers three months" + cite + "."
	default:
		if l.ValidityMonths > 0 {
			return fmt.Sprintf("This licence runs %s from the date it was issued (%s)%s.",
				plural(l.ValidityMonths, "month", "months"), l.ValidityBasis.Label(), cite)
		}
		return "This tool ships no validity period for this licence, because we could not confirm one that holds for every holder. Enter the dates printed on your own licence" + cite + "."
	}
}

// DeadlineNote explains the filing deadline and what it rests on, or returns an
// empty string where the deadline is simply the expiry date.
func (l Licence) DeadlineNote() string {
	switch {
	case l.FileByMonth > 0 && l.FileByDay > 0:
		return fmt.Sprintf("The renewal is due by %d %s each year, whatever date the licence itself runs to (%s%s).",
			l.FileByDay, time.Month(l.FileByMonth), l.DeadlineBasis.Label(), citationSuffix(l.Citation))
	case l.FilingLeadDays > 0:
		return fmt.Sprintf("The renewal has to be lodged %s before expiry (%s%s).",
			plural(l.FilingLeadDays, "day", "days"), l.DeadlineBasis.Label(), citationSuffix(l.Citation))
	default:
		return ""
	}
}

func citationSuffix(citation string) string {
	if citation == "" {
		return ""
	}
	return ", " + citation
}

// LodgeBy is the day the renewal actually has to be lodged: the expiry date, or
// the fixed annual deadline, or the expiry less the filing lead — moved off a
// Saturday, a Sunday or a non-working day the operator entered.
func (l Licence) LodgeBy(cal Calendar, rule ClosedDayRule) ActionDay {
	if l.Cadence == Perpetual || l.ExpiresOn.Zero() {
		return ActionDay{Rule: rule}
	}
	wanted := l.ExpiresOn
	switch {
	case l.FileByMonth > 0 && l.FileByDay > 0:
		if fixed := NextFixedDeadlineAfter(l.ExpiresOn, l.FileByMonth, l.FileByDay); !fixed.Zero() {
			wanted = fixed
		}
	case l.FilingLeadDays > 0:
		wanted = AddDays(l.ExpiresOn, -l.FilingLeadDays)
	}
	return cal.Resolve(wanted, rule)
}

// unverifiedFigures names every figure on this row that the tool supplied and
// could not source. An empty list means nothing here needs confirming.
func (l Licence) unverifiedFigures() []string {
	var out []string
	if l.Cadence == Anniversary && l.ValidityMonths > 0 && !l.ValidityBasis.Verified() {
		out = append(out, fmt.Sprintf("the %s validity period", plural(l.ValidityMonths, "month", "months")))
	}
	if l.Cadence == CalendarYear && !l.ValidityBasis.Verified() {
		out = append(out, "the calendar-year cycle")
	}
	if (l.FileByDay > 0 || l.FilingLeadDays > 0) && !l.DeadlineBasis.Verified() {
		out = append(out, "the filing deadline")
	}
	if l.FeeCentavos > 0 && !l.FeeBasis.Verified() {
		out = append(out, fmt.Sprintf("the ₱%s fee", l.FeeCentavos.Pesos()))
	}
	if l.oldDOHExpiry() {
		out = append(out, "the 31 December expiry this tool used to suggest")
	}
	return out
}

// Put saves a licence, replacing the one of the same kind. It validates first,
// so a rejected edit changes nothing.
//
// A figure the operator changed becomes theirs: if the validity period, the
// deadline or the fee differs from what was on the row before, its basis moves
// to the operator's own and stops being a draft reason, because they have just
// told the tool what it is. Everything else about the row's confirmation is
// left alone.
func (r *Register) Put(in Licence) (Licence, error) {
	in.canonicalise()
	if err := in.Validate(); err != nil {
		return Licence{}, err
	}
	for i, existing := range r.Licences {
		if existing.Kind != in.Kind {
			continue
		}
		if in.ValidityMonths != existing.ValidityMonths || in.Cadence != existing.Cadence {
			in.ValidityBasis = FromOperator
		}
		if in.FilingLeadDays != existing.FilingLeadDays || in.FileByDay != existing.FileByDay || in.FileByMonth != existing.FileByMonth {
			in.DeadlineBasis = FromOperator
		}
		if in.FeeCentavos != existing.FeeCentavos {
			in.FeeBasis = FromOperator
		}
		// The vault index and the renewal history belong to the licence, not
		// to the form: a form that does not carry them must not erase them.
		if len(in.VaultDocs) == 0 {
			in.VaultDocs = existing.VaultDocs
		}
		if len(in.History) == 0 {
			in.History = existing.History
		}
		r.Licences[i] = in
		r.sortLicences()
		return in, nil
	}
	if len(r.Licences) >= MaxLicences {
		return Licence{}, fmt.Errorf("this register already holds %d licences, which is as many as the tool keeps", MaxLicences)
	}
	r.Licences = append(r.Licences, in)
	r.sortLicences()
	return in, nil
}

// Remove drops one licence and reports whether there was one to drop. The
// documents it pointed at stay in the vault, orphaned rather than deleted:
// deleting somebody's scanned permit because they tidied a row is not a trade
// this tool makes.
func (r *Register) Remove(kind Kind) bool {
	for i, existing := range r.Licences {
		if existing.Kind == kind {
			r.Licences = append(r.Licences[:i], r.Licences[i+1:]...)
			return true
		}
	}
	return false
}

// Find looks one licence up.
func (r *Register) Find(kind Kind) (Licence, bool) {
	for _, existing := range r.Licences {
		if existing.Kind == kind {
			return existing, true
		}
	}
	return Licence{}, false
}

func (r *Register) at(kind Kind) (*Licence, error) {
	for i := range r.Licences {
		if r.Licences[i].Kind == kind {
			return &r.Licences[i], nil
		}
	}
	return nil, fmt.Errorf("no %s is on this register", kind)
}

// Confirm records that the operator has checked a row's figures against the
// issuing office. It is the only thing that lifts the DRAFT stamp.
func (r *Register) Confirm(kind Kind, on Date, note string) error {
	l, err := r.at(kind)
	if err != nil {
		return err
	}
	if on.Zero() {
		on = Today()
	}
	if err := boundYear(on, "confirmation date"); err != nil {
		return err
	}
	l.Confirmed = true
	l.ConfirmedOn = on
	l.ConfirmedNote = clip(note)
	return nil
}

// Unconfirm puts a row back to draft, for when the office said something
// different from what is on the screen.
func (r *Register) Unconfirm(kind Kind) error {
	l, err := r.at(kind)
	if err != nil {
		return err
	}
	l.Confirmed = false
	l.ConfirmedOn = Date{}
	l.ConfirmedNote = ""
	return nil
}

// RecordFiling notes that a renewal has been lodged and not yet granted. It
// does not touch the expiry date, and the dashboard goes on reporting the
// licence exactly as its expiry date makes it.
func (r *Register) RecordFiling(kind Kind, filing Filing) error {
	l, err := r.at(kind)
	if err != nil {
		return err
	}
	if filing.FiledOn.Zero() {
		return fmt.Errorf("when was it lodged? a filing needs the date you lodged it")
	}
	if err := boundYear(filing.FiledOn, "filing date"); err != nil {
		return err
	}
	filing.Reference = clip(filing.Reference)
	filing.Note = clip(filing.Note)
	l.Filing = &filing
	return nil
}

// ClearFiling drops a lodged renewal, for one withdrawn or entered by mistake.
func (r *Register) ClearFiling(kind Kind) error {
	l, err := r.at(kind)
	if err != nil {
		return err
	}
	if l.Filing == nil {
		return fmt.Errorf("no renewal is recorded as lodged for %s", l.Label)
	}
	l.Filing = nil
	return nil
}

// RecordGrant closes the loop: the new licence is in hand. The term it
// replaced is appended to the history, the new dates and number go on the row,
// and the lodged filing is cleared.
//
// The row is put back to DRAFT if it still relies on a figure the tool could
// not source, because a new licence is exactly when the period should be read
// off the paper again.
func (r *Register) RecordGrant(kind Kind, number string, issuedOn, expiresOn Date, on Date) error {
	l, err := r.at(kind)
	if err != nil {
		return err
	}
	if l.Cadence == Perpetual {
		return fmt.Errorf("%s does not expire, so there is no renewal to record", l.Label)
	}
	if expiresOn.Zero() {
		return fmt.Errorf("what date does the new licence run to? enter the expiry printed on it")
	}
	if err := boundYear(issuedOn, "issue date"); err != nil {
		return err
	}
	if err := boundYear(expiresOn, "expiry date"); err != nil {
		return err
	}
	if !issuedOn.Zero() && expiresOn.Before(issuedOn) {
		return fmt.Errorf("the new licence cannot expire on %s, before it was issued on %s", expiresOn, issuedOn)
	}
	if on.Zero() {
		on = Today()
	}
	if !l.ExpiresOn.Zero() || l.Number != "" {
		l.History = append(l.History, Period{
			Number:       l.Number,
			IssuedOn:     l.IssuedOn,
			ExpiresOn:    l.ExpiresOn,
			SupersededOn: on,
		})
	}
	if trimmed := clip(number); trimmed != "" {
		l.Number = trimmed
	}
	l.IssuedOn = issuedOn
	l.ExpiresOn = expiresOn
	l.Filing = nil
	for i := range l.Checklist {
		l.Checklist[i].Done = false
	}
	if len(l.unverifiedFigures()) > 0 {
		l.Confirmed = false
		l.ConfirmedOn = Date{}
	}
	return nil
}

// SetChecklistItem ticks or unticks one line of a renewal checklist.
func (r *Register) SetChecklistItem(kind Kind, index int, done bool) error {
	l, err := r.at(kind)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(l.Checklist) {
		return fmt.Errorf("there is no checklist line %d on %s", index+1, l.Label)
	}
	l.Checklist[index].Done = done
	return nil
}

// AddPreset puts one shipped starting entry on the register, leaving any row
// already there alone — adding a starting entry must never wipe dates somebody
// typed.
func (r *Register) AddPreset(kind Kind) (Licence, error) {
	preset, ok := PresetFor(kind)
	if !ok {
		return Licence{}, fmt.Errorf("%q is not one of the licences this tool ships a starting entry for; add it as your own instead", kind)
	}
	if existing, found := r.Find(kind); found {
		return existing, nil
	}
	return r.Put(preset.ToLicence())
}

// AddAllPresets puts the whole starting list on the register, skipping anything
// already there, and returns what it added.
func (r *Register) AddAllPresets() ([]Licence, error) {
	added := make([]Licence, 0, len(AllPresets()))
	for _, preset := range AllPresets() {
		if _, found := r.Find(preset.Kind); found {
			continue
		}
		saved, err := r.Put(preset.ToLicence())
		if err != nil {
			return added, err
		}
		added = append(added, saved)
	}
	return added, nil
}

// Gaps lists the shipped starting entries that are not on the register.
//
// A gap is NOT a finding that the establishment is operating unlawfully, and
// the tool never treats it as one: whether a business needs an FDA Licence to
// Operate, a DOH facility licence, a DTI registration or an SEC registration
// depends on what it does and how it is owned, and only the operator knows.
// A gap is a prompt to decide.
func (r *Register) Gaps() []Preset {
	var out []Preset
	for _, preset := range AllPresets() {
		if _, found := r.Find(preset.Kind); !found {
			out = append(out, preset)
		}
	}
	return out
}

func (r *Register) sortLicences() {
	order := presetOrder()
	rank := func(l Licence) int {
		if i, ok := order[l.Kind]; ok {
			return i
		}
		return len(order)
	}
	sort.SliceStable(r.Licences, func(i, j int) bool {
		a, b := r.Licences[i], r.Licences[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		return a.Kind < b.Kind
	})
}

func presetOrder() map[Kind]int {
	all := AllPresets()
	out := make(map[Kind]int, len(all))
	for i, p := range all {
		out[p.Kind] = i
	}
	return out
}

// Row is one line of the dashboard: the licence, where it stands, and how much
// of its renewal checklist is done.
type Row struct {
	Licence Licence `json:"licence"`
	Status  Status  `json:"status"`
	// AsOf is the day the row was read, carried so a prepared reminder can say
	// which day's dashboard it came from.
	AsOf Date `json:"asOf"`
	// Ready and ReadyOf are the ticked and total checklist lines.
	Ready   int `json:"ready"`
	ReadyOf int `json:"readyOf"`
	// Docs is how many documents in the vault belong to this licence.
	Docs int `json:"docs"`
	// LawUpdate is set where the row still carries a figure or an office this
	// tool used to ship and has since corrected.
	LawUpdate *LawUpdate `json:"lawUpdate"`
}

// Dashboard is every licence, worst first. This is the view that answers "what
// do I have to deal with".
func (r *Register) Dashboard(asOf Date) []Row {
	rows := make([]Row, 0, len(r.Licences))
	for _, l := range r.Licences {
		row := Row{
			Licence: l,
			AsOf:    asOf,
			Status:  StatusOf(l, asOf, r.Windows, r.Calendar, r.ClosedDayRule),
			ReadyOf: len(l.Checklist),
			Docs:    len(l.VaultDocs),

			LawUpdate: l.LawUpdate(),
		}
		for _, item := range l.Checklist {
			if item.Done {
				row.Ready++
			}
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if ra, rb := a.Status.rank(), b.Status.rank(); ra != rb {
			return ra < rb
		}
		if a.Status.DaysLeft != b.Status.DaysLeft {
			return a.Status.DaysLeft < b.Status.DaysLeft
		}
		return a.Licence.Label < b.Licence.Label
	})
	return rows
}

// DueWithin is every licence whose renewal falls inside a window of days from a
// day — the list a prepared reminder is built from. A lapsed licence is always
// in it, however long ago it lapsed, because a lapsed licence that has dropped
// off the list is the failure this tool exists to prevent.
func (r *Register) DueWithin(asOf Date, days int) []Row {
	var out []Row
	for _, row := range r.Dashboard(asOf) {
		switch row.Status.Level {
		case LevelLapsed, LevelUnknown:
			out = append(out, row)
		case LevelNotice, LevelWarn, LevelUrgent, LevelOK:
			if row.Status.DaysLeft <= days {
				out = append(out, row)
			}
		}
	}
	return out
}

// FeesDue totals the recorded renewal fees of a set of rows, in centavos. It is
// a sum of what the operator typed in, not an assessment: a mayor's permit is
// assessed from declared gross receipts and this tool does not compute it.
func FeesDue(rows []Row) Centavos {
	var total Centavos
	for _, row := range rows {
		total += row.Licence.FeeCentavos
	}
	return total
}

// SuggestExpiry works an expiry date out from an issue date and the licence's
// cycle, so the operator does not have to count months. It returns false, with
// a reason, where there is nothing to work from — which is the honest answer
// for an FDA Licence to Operate. The date on the paper always wins over this.
func (r *Register) SuggestExpiry(kind Kind, issuedOn Date) (Date, bool, string) {
	cadence := Anniversary
	months := 0
	if existing, found := r.Find(kind); found {
		cadence, months = existing.Cadence, existing.ValidityMonths
	} else if preset, ok := PresetFor(kind); ok {
		cadence, months = preset.Cadence, preset.ValidityMonths
	}
	if cadence == Perpetual {
		return Date{}, false, "this registration does not expire, so there is nothing to work out"
	}
	if issuedOn.Zero() {
		return Date{}, false, "enter the issue date first"
	}
	if existing, found := r.Find(kind); found && cadence == CalendarYear {
		if update := existing.LawUpdate(); update != nil {
			return Date{}, false, update.Text
		}
	}
	if cadence == CalendarYear {
		return EndOfYear(issuedOn), true, "this licence runs to 31 December of the year it was issued in — confirm that with the issuing office, because the tool could not source it"
	}
	if months <= 0 {
		return Date{}, false, "this tool ships no validity period for this licence, because we could not confirm one that holds for every holder — enter the date printed on the paper"
	}
	return ExpiryFrom(issuedOn, months), true, ""
}
