package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/fda-ph-license-renewal-tracker/internal/licences"
)

// maxBodyBytes caps every JSON request body. The interface never sends
// anything large; a stored document goes through its own endpoint with its own
// larger cap.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab reading somebody's licence numbers or pulling a document out of the
	// vault.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	s.mux.HandleFunc("GET /api/suggest-expiry", s.handleSuggestExpiry)
	s.mux.HandleFunc("GET /api/vault/doc", s.handleGetDocument)
	s.mux.HandleFunc("GET /api/vault/verify", s.handleVerifyDocument)

	s.mux.HandleFunc("PUT /api/licence", s.handlePutLicence)
	s.mux.HandleFunc("DELETE /api/licence", s.handleDeleteLicence)
	s.mux.HandleFunc("POST /api/preset", s.handleAddPreset)
	s.mux.HandleFunc("POST /api/law-update", s.handleLawUpdate)
	s.mux.HandleFunc("PUT /api/checklist", s.handlePutChecklist)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	s.mux.HandleFunc("POST /api/confirm", s.handleConfirm)
	s.mux.HandleFunc("POST /api/filing", s.handleFiling)
	s.mux.HandleFunc("DELETE /api/filing", s.handleClearFiling)
	s.mux.HandleFunc("POST /api/grant", s.handleGrant)
	s.mux.HandleFunc("POST /api/holiday", s.handleAddHoliday)
	s.mux.HandleFunc("DELETE /api/holiday", s.handleRemoveHoliday)
	s.mux.HandleFunc("POST /api/reminders", s.handlePrepareReminders)
	s.mux.HandleFunc("PUT /api/reminder", s.handleMarkReminder)
	s.mux.HandleFunc("DELETE /api/reminders", s.handleForgetReminders)
	s.mux.HandleFunc("POST /api/vault/doc", s.handleAddDocument)
	s.mux.HandleFunc("DELETE /api/vault/doc", s.handleDeleteDocument)
}

// ---------- reads ----------

type authorityInfo struct {
	Code  licences.Authority `json:"code"`
	Label string             `json:"label"`
}

type cadenceInfo struct {
	Code  licences.Cadence `json:"code"`
	Label string           `json:"label"`
}

type defaultsInfo struct {
	Windows        []int  `json:"windows"`
	FilingLeadDays int    `json:"filingLeadDays"`
	LGUDeadline    string `json:"lguDeadline"`
	MaxDocMiB      int64  `json:"maxDocMiB"`
	AllowedExts    string `json:"allowedExts"`
}

type stateResponse struct {
	Today         licences.Date          `json:"today"`
	DataFile      string                 `json:"dataFile"`
	VaultDir      string                 `json:"vaultDir"`
	Holder        licences.Holder        `json:"holder"`
	Windows       licences.Windows       `json:"windows"`
	Calendar      licences.Calendar      `json:"calendar"`
	ClosedDayRule licences.ClosedDayRule `json:"closedDayRule"`
	RuleLabel     string                 `json:"closedDayRuleLabel"`
	Licences      []licences.Licence     `json:"licences"`
	Presets       []licences.Preset      `json:"presets"`
	Gaps          []licences.Preset      `json:"gaps"`
	Vault         []licences.VaultDoc    `json:"vault"`
	Reminders     []licences.Reminder    `json:"reminders"`
	Authorities   []authorityInfo        `json:"authorities"`
	Cadences      []cadenceInfo          `json:"cadences"`
	Defaults      defaultsInfo           `json:"defaults"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:    licences.Today(),
		DataFile: s.store.Path(),
		VaultDir: s.store.VaultDir(),
		Presets:  licences.AllPresets(),
		Licences: []licences.Licence{},
		Gaps:     []licences.Preset{},
		Vault:    []licences.VaultDoc{},
		Defaults: defaultsInfo{
			Windows:        licences.DefaultWindows().Days(),
			FilingLeadDays: licences.DefaultFilingLeadDays,
			LGUDeadline: fmt.Sprintf("%d January (Republic Act No. 7160, s. 167)",
				licences.LGUDeadlineDay),
			MaxDocMiB:   licences.MaxVaultFileBytes >> 20,
			AllowedExts: strings.Join(licences.AllowedExtensions(), " "),
		},
	}
	for _, a := range licences.AllAuthorities() {
		out.Authorities = append(out.Authorities, authorityInfo{Code: a, Label: a.Label()})
	}
	for _, c := range licences.AllCadences() {
		out.Cadences = append(out.Cadences, cadenceInfo{Code: c, Label: c.Label()})
	}

	s.store.Read(func(register *licences.Register) {
		out.Holder = register.Holder
		out.Windows = register.Windows
		out.Calendar = register.Calendar
		out.ClosedDayRule = register.ClosedDayRule
		out.RuleLabel = register.ClosedDayRule.Label()
		out.Licences = append(out.Licences, register.Licences...)
		out.Gaps = append(out.Gaps, register.Gaps()...)
		out.Vault = append(out.Vault, register.Vault...)
		out.Reminders = append(out.Reminders, register.Reminders...)
	})
	if out.Reminders == nil {
		out.Reminders = []licences.Reminder{}
	}
	writeJSON(w, http.StatusOK, out)
}

type dashboardResponse struct {
	AsOf   licences.Date     `json:"asOf"`
	Rows   []licences.Row    `json:"rows"`
	Counts licences.Counts   `json:"counts"`
	Fees   licences.Centavos `json:"feesRecorded"`
	// Draft is true when any row on the dashboard is a draft, so the whole
	// view can be stamped rather than only its rows.
	Draft bool `json:"draft"`
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	asOf, err := asOfParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := dashboardResponse{AsOf: asOf, Rows: []licences.Row{}}
	s.store.Read(func(register *licences.Register) {
		out.Rows = append(out.Rows, register.Dashboard(asOf)...)
	})
	out.Counts = licences.Summarise(out.Rows)
	out.Fees = licences.FeesDue(out.Rows)
	out.Draft = out.Counts.Draft > 0
	writeJSON(w, http.StatusOK, out)
}

type suggestResponse struct {
	Suggested licences.Date `json:"suggested"`
	Found     bool          `json:"found"`
	Note      string        `json:"note"`
}

func (s *Server) handleSuggestExpiry(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	kind, err := licences.ParseKind(query.Get("kind"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	issuedOn, err := licences.ParseDate(query.Get("issuedOn"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out suggestResponse
	s.store.Read(func(register *licences.Register) {
		out.Suggested, out.Found, out.Note = register.SuggestExpiry(kind, issuedOn)
	})
	writeJSON(w, http.StatusOK, out)
}

// ---------- the vault ----------

func (s *Server) handleAddDocument(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	kind := licences.Kind("")
	if raw := strings.TrimSpace(query.Get("kind")); raw != "" {
		parsed, err := licences.ParseKind(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		kind = parsed
	}
	// Only the extension of the operator's filename is kept, and only to say
	// what the file is. The name itself often carries a licence number or a
	// person's name and never reaches the disk.
	doc, err := licences.NewVaultDoc(kind, query.Get("title"), query.Get("filename"), query.Get("note"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	saved, err := s.store.AddDocument(doc, http.MaxBytesReader(w, r.Body, licences.MaxVaultFileBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	file, doc, err := s.store.OpenDocument(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", licences.ContentTypeFor(doc.Ext))
	w.Header().Set("Content-Length", strconv.FormatInt(doc.Bytes, 10))
	// The download is named by the opaque identifier, never by the title, the
	// licence number or anything else that identifies the business or a
	// person — a filename ends up in a downloads folder and in a backup
	// listing.
	w.Header().Set("Content-Disposition", `attachment; filename="`+doc.StoredName()+`"`)
	_, _ = io.Copy(w, file)
}

type verifyResponse struct {
	Matches  bool   `json:"matches"`
	Recorded string `json:"recorded"`
	Found    string `json:"found"`
	Note     string `json:"note"`
}

func (s *Server) handleVerifyDocument(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	matches, recorded, found, err := s.store.VerifyDocument(id)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	out := verifyResponse{Matches: matches, Recorded: recorded, Found: found}
	if matches {
		out.Note = "The file in the vault is byte for byte the one that was stored. This is a checksum of one file and nothing more: the vault is not a hash chain and this tool does not claim to be tamper-evident."
	} else {
		out.Note = "The file in the vault is NOT the one that was stored — its checksum has changed. It may have been replaced, re-saved by another program, or damaged. Find out which before you rely on it."
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.DeleteDocument(id); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

// ---------- writes ----------

func (s *Server) handlePutLicence(w http.ResponseWriter, r *http.Request) {
	var in licences.Licence
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licences.Licence
	if err := s.store.Write(func(register *licences.Register) error {
		var err error
		saved, err = register.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteLicence(w http.ResponseWriter, r *http.Request) {
	kind, err := licences.ParseKind(r.URL.Query().Get("kind"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *licences.Register) error {
		if !register.Remove(kind) {
			return fmt.Errorf("no %s is on the register", kind)
		}
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"removed": string(kind),
		"note":    "any documents filed against it are still in the vault, shown as unfiled",
	})
}

type addPresetResponse struct {
	Added []licences.Licence `json:"added"`
}

func (s *Server) handleAddPreset(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	out := addPresetResponse{Added: []licences.Licence{}}

	if raw := strings.TrimSpace(query.Get("kind")); raw != "" {
		kind, err := licences.ParseKind(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := s.store.Write(func(register *licences.Register) error {
			added, err := register.AddPreset(kind)
			if err != nil {
				return err
			}
			out.Added = append(out.Added, added)
			return nil
		}); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
		return
	}

	if err := s.store.Write(func(register *licences.Register) error {
		added, err := register.AddAllPresets()
		if err != nil {
			return err
		}
		out.Added = append(out.Added, added...)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type lawUpdateRequest struct {
	Kind licences.Kind `json:"kind"`
	Code string        `json:"code"`
}

func (s *Server) handleLawUpdate(w http.ResponseWriter, r *http.Request) {
	var in lawUpdateRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licences.Licence
	if err := s.store.Write(func(register *licences.Register) error {
		var err error
		saved, err = register.TakeLawUpdate(in.Kind, in.Code)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type checklistRequest struct {
	Kind  licences.Kind `json:"kind"`
	Index int           `json:"index"`
	Done  bool          `json:"done"`
}

func (s *Server) handlePutChecklist(w http.ResponseWriter, r *http.Request) {
	var in checklistRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licences.Licence
	if err := s.store.Write(func(register *licences.Register) error {
		if err := register.SetChecklistItem(in.Kind, in.Index, in.Done); err != nil {
			return err
		}
		saved, _ = register.Find(in.Kind)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsRequest struct {
	Holder        *licences.Holder   `json:"holder"`
	Windows       *licences.Windows  `json:"windows"`
	Calendar      *licences.Calendar `json:"calendar"`
	ClosedDayRule *string            `json:"closedDayRule"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *licences.Register) error {
		if in.Windows != nil {
			if err := in.Windows.Validate(); err != nil {
				return err
			}
			register.Windows = in.Windows.Normalise()
		}
		if in.Holder != nil {
			register.Holder = *in.Holder
		}
		if in.Calendar != nil {
			register.Calendar = in.Calendar.Normalise()
		}
		if in.ClosedDayRule != nil {
			rule, err := licences.ParseClosedDayRule(*in.ClosedDayRule)
			if err != nil {
				return err
			}
			register.ClosedDayRule = rule
		}
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type confirmRequest struct {
	Kind      licences.Kind `json:"kind"`
	Confirmed bool          `json:"confirmed"`
	On        licences.Date `json:"on"`
	Note      string        `json:"note"`
}

func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var in confirmRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licences.Licence
	if err := s.store.Write(func(register *licences.Register) error {
		var err error
		if in.Confirmed {
			err = register.Confirm(in.Kind, in.On, in.Note)
		} else {
			err = register.Unconfirm(in.Kind)
		}
		if err != nil {
			return err
		}
		saved, _ = register.Find(in.Kind)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type filingRequest struct {
	Kind      licences.Kind `json:"kind"`
	FiledOn   licences.Date `json:"filedOn"`
	Reference string        `json:"reference"`
	Note      string        `json:"note"`
}

func (s *Server) handleFiling(w http.ResponseWriter, r *http.Request) {
	var in filingRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licences.Licence
	if err := s.store.Write(func(register *licences.Register) error {
		if err := register.RecordFiling(in.Kind, licences.Filing{
			FiledOn:   in.FiledOn,
			Reference: in.Reference,
			Note:      in.Note,
		}); err != nil {
			return err
		}
		saved, _ = register.Find(in.Kind)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleClearFiling(w http.ResponseWriter, r *http.Request) {
	kind, err := licences.ParseKind(r.URL.Query().Get("kind"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *licences.Register) error {
		return register.ClearFiling(kind)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"cleared": string(kind)})
}

type grantRequest struct {
	Kind      licences.Kind `json:"kind"`
	Number    string        `json:"number"`
	IssuedOn  licences.Date `json:"issuedOn"`
	ExpiresOn licences.Date `json:"expiresOn"`
	On        licences.Date `json:"on"`
}

func (s *Server) handleGrant(w http.ResponseWriter, r *http.Request) {
	var in grantRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved licences.Licence
	if err := s.store.Write(func(register *licences.Register) error {
		if err := register.RecordGrant(in.Kind, in.Number, in.IssuedOn, in.ExpiresOn, in.On); err != nil {
			return err
		}
		saved, _ = register.Find(in.Kind)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAddHoliday(w http.ResponseWriter, r *http.Request) {
	var in licences.Holiday
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *licences.Register) error {
		return register.Calendar.AddHoliday(in)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleRemoveHoliday(w http.ResponseWriter, r *http.Request) {
	on, err := licences.ParseDate(r.URL.Query().Get("on"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *licences.Register) error {
		if !register.Calendar.RemoveHoliday(on) {
			return fmt.Errorf("%s is not on your non-working day calendar", on)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.handleState(w, r)
}

type prepareRequest struct {
	AsOf    licences.Date `json:"asOf"`
	Days    int           `json:"days"`
	Channel string        `json:"channel"`
}

type prepareResponse struct {
	Prepared []licences.Reminder `json:"prepared"`
	Note     string              `json:"note"`
}

func (s *Server) handlePrepareReminders(w http.ResponseWriter, r *http.Request) {
	var in prepareRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	channel, err := licences.ParseChannel(in.Channel)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.AsOf.Zero() {
		in.AsOf = licences.Today()
	}
	if in.Days <= 0 {
		in.Days = licences.DefaultNoticeDays
	}
	if in.Days > licences.MaxWindowDays {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%d days is further ahead than this tool will look", in.Days))
		return
	}

	out := prepareResponse{Prepared: []licences.Reminder{}}
	if err := s.store.Write(func(register *licences.Register) error {
		prepared, err := register.PrepareReminders(in.AsOf, in.Days, channel)
		if err != nil {
			return err
		}
		out.Prepared = append(out.Prepared, prepared...)
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out.Note = "These messages are written, not sent. Tap each link to open it in your own mail or messaging app and send it yourself, then mark it sent here. This tool sent nothing."
	writeJSON(w, http.StatusOK, out)
}

type markReminderRequest struct {
	ID   string        `json:"id"`
	Sent bool          `json:"sent"`
	On   licences.Date `json:"on"`
}

func (s *Server) handleMarkReminder(w http.ResponseWriter, r *http.Request) {
	var in markReminderRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *licences.Register) error {
		return register.MarkReminderSent(in.ID, in.On, in.Sent)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": in.ID, "sent": in.Sent})
}

func (s *Server) handleForgetReminders(w http.ResponseWriter, r *http.Request) {
	forgotten := 0
	if err := s.store.Write(func(register *licences.Register) error {
		forgotten = register.ForgetReminders()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"forgotten": forgotten})
}

// ---------- plumbing ----------

// asOfParam reads the day being asked about. The interface normally leaves it
// off and gets today, but it can be set to look ahead — "where will we be on
// the second of January?" — or back.
func asOfParam(r *http.Request) (licences.Date, error) {
	raw := r.URL.Query().Get("asOf")
	if strings.TrimSpace(raw) == "" {
		return licences.Today(), nil
	}
	parsed, err := licences.ParseDate(raw)
	if err != nil {
		return licences.Date{}, err
	}
	if parsed.Zero() {
		return licences.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
