package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/fda-ph-license-renewal-tracker/internal/licences"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store := newStore(t)
	ui := os.DirFS(t.TempDir())
	return NewServer(store, ui), store
}

func call(t *testing.T, s *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal the request: %v", err)
		}
		reader = strings.NewReader(string(raw))
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestStateCarriesTheStartingListAndTheDefaults(t *testing.T) {
	s, store := newTestServer(t)
	rec := call(t, s, http.MethodGet, "/api/state", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state = %d: %s", rec.Code, rec.Body)
	}
	got := decode[stateResponse](t, rec)
	if len(got.Presets) != len(licences.AllPresets()) {
		t.Fatalf("state carries %d starting entries, want %d", len(got.Presets), len(licences.AllPresets()))
	}
	if len(got.Gaps) != len(licences.AllPresets()) {
		t.Fatalf("an empty register reports %d gaps, want all of them", len(got.Gaps))
	}
	if got.DataFile != store.Path() || got.VaultDir != store.VaultDir() {
		t.Fatalf("state does not name the files: %+v", got)
	}
	if len(got.Defaults.Windows) != 3 || got.Defaults.Windows[0] != 90 {
		t.Fatalf("defaults = %+v, want 90/60/30", got.Defaults)
	}
	if !strings.Contains(got.Defaults.LGUDeadline, "7160") {
		t.Fatalf("the LGU deadline is not cited: %q", got.Defaults.LGUDeadline)
	}
	if got.ClosedDayRule != licences.MoveEarlier {
		t.Fatalf("closed-day rule = %q, want the safe one", got.ClosedDayRule)
	}
	// The security headers a local tool still owes.
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("the nosniff header is missing")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the no-store header is missing")
	}
}

func TestPutAndDeleteALicence(t *testing.T) {
	s, _ := newTestServer(t)

	rec := call(t, s, http.MethodPut, "/api/licence", map[string]any{
		"kind": "fda-lto", "authority": "FDA", "label": "FDA Licence to Operate",
		"cadence": "anniversary", "expiresOn": "2027-01-16", "feeCentavos": "1,055.50",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/licence = %d: %s", rec.Code, rec.Body)
	}
	saved := decode[licences.Licence](t, rec)
	// A fee typed in pesos is held in centavos.
	if saved.FeeCentavos != 105550 {
		t.Fatalf("fee = %d centavos, want 105550", saved.FeeCentavos)
	}

	rec = call(t, s, http.MethodGet, "/api/dashboard?asOf=2026-12-15", nil)
	board := decode[dashboardResponse](t, rec)
	if len(board.Rows) != 1 {
		t.Fatalf("the dashboard has %d rows, want 1", len(board.Rows))
	}
	if board.Fees != 105550 {
		t.Fatalf("recorded fees = %d, want 105550", board.Fees)
	}
	// 16 January 2027 is a Saturday, so the day to lodge by moves back.
	if board.Rows[0].Status.LodgeBy.On.String() != "2027-01-15" {
		t.Fatalf("lodge-by = %s, want the Friday", board.Rows[0].Status.LodgeBy.On)
	}

	rec = call(t, s, http.MethodDelete, "/api/licence?kind=fda-lto", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/licence = %d: %s", rec.Code, rec.Body)
	}
	rec = call(t, s, http.MethodDelete, "/api/licence?kind=fda-lto", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleting it twice = %d, want 404", rec.Code)
	}
}

func TestRejectedWritesComeBackAsErrors(t *testing.T) {
	s, _ := newTestServer(t)
	cases := []struct {
		name   string
		method string
		target string
		body   any
		want   int
	}{
		{"a licence with no code", http.MethodPut, "/api/licence", map[string]any{"label": "x"}, http.StatusBadRequest},
		{"an expiry before the issue date", http.MethodPut, "/api/licence",
			map[string]any{"kind": "fda-lto", "label": "LTO", "issuedOn": "2026-06-01", "expiresOn": "2026-01-01"}, http.StatusBadRequest},
		{"a fee that is not a number", http.MethodPut, "/api/licence",
			map[string]any{"kind": "fda-lto", "label": "LTO", "feeCentavos": "about twelve thousand"}, http.StatusBadRequest},
		{"a field the tool does not know", http.MethodPut, "/api/licence",
			map[string]any{"kind": "fda-lto", "label": "LTO", "colour": "blue"}, http.StatusBadRequest},
		{"a bad as-of date", http.MethodGet, "/api/dashboard?asOf=15/12/2026", nil, http.StatusBadRequest},
		{"a starting entry that does not exist", http.MethodPost, "/api/preset?kind=no-such-thing", nil, http.StatusBadRequest},
		{"a window beyond the cap", http.MethodPut, "/api/settings",
			map[string]any{"windows": map[string]int{"noticeDays": 99999}}, http.StatusBadRequest},
		{"an unknown closed-day rule", http.MethodPut, "/api/settings",
			map[string]any{"closedDayRule": "sideways"}, http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := call(t, s, c.method, c.target, c.body)
			if rec.Code != c.want {
				t.Fatalf("%s %s = %d, want %d: %s", c.method, c.target, rec.Code, c.want, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), "error") {
				t.Fatalf("the response carries no error: %s", rec.Body)
			}
		})
	}
}

func TestConfirmLiftsTheDraftStamp(t *testing.T) {
	s, _ := newTestServer(t)
	// The row as a version before 22 December 2026 saved it.
	if rec := call(t, s, http.MethodPut, "/api/licence", map[string]any{
		"kind": "doh-facility-lto", "authority": "DOH", "label": "DOH Licence to Operate",
		"cadence": "calendar-year", "expiresOn": "2026-12-31", "validityBasis": "practice",
	}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/licence = %d: %s", rec.Code, rec.Body)
	}

	board := decode[dashboardResponse](t, call(t, s, http.MethodGet, "/api/dashboard?asOf=2026-12-15", nil))
	if !board.Draft || board.Counts.Draft != 1 {
		t.Fatalf("the dashboard is not stamped a draft: %+v", board.Counts)
	}

	rec := call(t, s, http.MethodPost, "/api/confirm", map[string]any{
		"kind": "doh-facility-lto", "confirmed": true, "on": "2026-12-15", "note": "rang the regional office",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/confirm = %d: %s", rec.Code, rec.Body)
	}
	board = decode[dashboardResponse](t, call(t, s, http.MethodGet, "/api/dashboard?asOf=2026-12-15", nil))
	if board.Draft {
		t.Fatalf("the dashboard is still a draft after confirming: %+v", board.Counts)
	}

	if board.Rows[0].LawUpdate == nil {
		t.Fatal("the saved 31 December cycle is not named as out of date")
	}
	if rec := call(t, s, http.MethodPost, "/api/law-update", map[string]any{"kind": "doh-facility-lto", "code": "nonsense"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("a made-up correction = %d", rec.Code)
	}
	if rec := call(t, s, http.MethodPost, "/api/law-update", map[string]any{"kind": "doh-facility-lto", "code": "doh-primary-care"}); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/law-update = %d: %s", rec.Code, rec.Body)
	}
	board = decode[dashboardResponse](t, call(t, s, http.MethodGet, "/api/dashboard?asOf=2026-12-15", nil))
	if got := board.Rows[0].Licence; got.ValidityMonths != 36 || got.ExpiresOn.String() != "2026-12-31" {
		t.Fatalf("after taking the correction: %+v", got)
	}
}

func TestFilingThenGrantOverTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	if rec := call(t, s, http.MethodPut, "/api/licence", map[string]any{
		"kind": "fda-lto", "authority": "FDA", "label": "LTO", "cadence": "anniversary",
		"expiresOn": "2026-12-31", "confirmed": true,
	}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/licence = %d: %s", rec.Code, rec.Body)
	}

	rec := call(t, s, http.MethodPost, "/api/filing", map[string]any{
		"kind": "fda-lto", "filedOn": "2026-11-20", "reference": "application reference",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/filing = %d: %s", rec.Code, rec.Body)
	}
	board := decode[dashboardResponse](t, call(t, s, http.MethodGet, "/api/dashboard?asOf=2027-01-10", nil))
	row := board.Rows[0]
	if !row.Status.RenewalFiled {
		t.Fatal("the lodged renewal is not on the dashboard")
	}
	// Still lapsed: a lodged application is not a licence.
	if row.Status.Level != licences.LevelLapsed {
		t.Fatalf("level = %q, want lapsed despite the filing", row.Status.Level)
	}

	rec = call(t, s, http.MethodPost, "/api/grant", map[string]any{
		"kind": "fda-lto", "number": "LTO-NEW", "issuedOn": "2027-01-12", "expiresOn": "2029-01-11", "on": "2027-01-12",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/grant = %d: %s", rec.Code, rec.Body)
	}
	granted := decode[licences.Licence](t, rec)
	if granted.Filing != nil || granted.ExpiresOn.String() != "2029-01-11" || len(granted.History) != 1 {
		t.Fatalf("after the grant: %+v", granted)
	}

	rec = call(t, s, http.MethodDelete, "/api/filing?kind=fda-lto", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("clearing a filing that is not there = %d, want 400", rec.Code)
	}
}

func TestNonWorkingDayCalendarOverTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	if rec := call(t, s, http.MethodPut, "/api/licence", map[string]any{
		"kind": "mayors-permit", "authority": "LGU", "label": "Mayor's permit",
		"cadence": "calendar-year", "expiresOn": "2026-12-31",
		"fileByMonth": 1, "fileByDay": 20, "deadlineBasis": "statute", "confirmed": true,
	}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/licence = %d: %s", rec.Code, rec.Body)
	}

	board := decode[dashboardResponse](t, call(t, s, http.MethodGet, "/api/dashboard?asOf=2027-01-05", nil))
	if got := board.Rows[0].Status.LodgeBy.On.String(); got != "2027-01-20" {
		t.Fatalf("lodge-by = %s, want the statutory 20 January", got)
	}

	rec := call(t, s, http.MethodPost, "/api/holiday", map[string]any{
		"on": "2027-01-20", "name": "city fiesta", "source": "city ordinance",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/holiday = %d: %s", rec.Code, rec.Body)
	}
	board = decode[dashboardResponse](t, call(t, s, http.MethodGet, "/api/dashboard?asOf=2027-01-05", nil))
	lodge := board.Rows[0].Status.LodgeBy
	if lodge.On.String() != "2027-01-19" || !lodge.Moved {
		t.Fatalf("lodge-by = %+v, want it moved to the 19th", lodge)
	}
	if !strings.Contains(lodge.Why, "city fiesta") {
		t.Fatalf("why = %q, want it to name the holiday", lodge.Why)
	}
	// The licence's own expiry date never moved.
	if board.Rows[0].Licence.ExpiresOn.String() != "2026-12-31" {
		t.Fatalf("the expiry moved to %s", board.Rows[0].Licence.ExpiresOn)
	}

	rec = call(t, s, http.MethodDelete, "/api/holiday?on=2027-01-20", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/holiday = %d: %s", rec.Code, rec.Body)
	}
	rec = call(t, s, http.MethodDelete, "/api/holiday?on=2027-01-20", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleting it twice = %d, want 404", rec.Code)
	}
}

func TestRemindersArePreparedNotSent(t *testing.T) {
	s, _ := newTestServer(t)
	if rec := call(t, s, http.MethodPut, "/api/settings", map[string]any{
		"holder": map[string]string{"name": "Botika", "email": "owner@example.test", "mobile": "+639170000000"},
	}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings = %d: %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, http.MethodPut, "/api/licence", map[string]any{
		"kind": "fda-lto", "authority": "FDA", "label": "LTO", "cadence": "anniversary",
		"expiresOn": "2027-01-20", "confirmed": true,
	}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/licence = %d: %s", rec.Code, rec.Body)
	}

	rec := call(t, s, http.MethodPost, "/api/reminders", map[string]any{
		"asOf": "2026-12-15", "days": 90, "channel": "email",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/reminders = %d: %s", rec.Code, rec.Body)
	}
	got := decode[prepareResponse](t, rec)
	if len(got.Prepared) != 1 {
		t.Fatalf("prepared %d, want 1", len(got.Prepared))
	}
	if got.Prepared[0].Sent {
		t.Fatal("a prepared reminder came back marked sent")
	}
	if !strings.HasPrefix(got.Prepared[0].Link, "mailto:") {
		t.Fatalf("link = %q, want a mailto: link", got.Prepared[0].Link)
	}
	if !strings.Contains(got.Note, "sent nothing") {
		t.Fatalf("note = %q, want it to say the tool sent nothing", got.Note)
	}

	id := got.Prepared[0].ID
	if rec := call(t, s, http.MethodPut, "/api/reminder", map[string]any{
		"id": id, "sent": true, "on": "2026-12-15",
	}); rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/reminder = %d: %s", rec.Code, rec.Body)
	}
	state := decode[stateResponse](t, call(t, s, http.MethodGet, "/api/state", nil))
	if len(state.Reminders) != 1 || !state.Reminders[0].Sent {
		t.Fatalf("the log does not show it sent: %+v", state.Reminders)
	}

	// Nothing due and nothing lapsed must be an error, never a silent empty
	// list that reads as all clear.
	rec = call(t, s, http.MethodPost, "/api/reminders", map[string]any{
		"asOf": "2020-01-01", "days": 30, "channel": "email",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("preparing with nothing due = %d, want 400", rec.Code)
	}

	if rec := call(t, s, http.MethodDelete, "/api/reminders", nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/reminders = %d: %s", rec.Code, rec.Body)
	}
}

func TestVaultRoundTripOverTheAPI(t *testing.T) {
	s, store := newTestServer(t)
	if rec := call(t, s, http.MethodPost, "/api/preset?kind=fda-lto", nil); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/preset = %d: %s", rec.Code, rec.Body)
	}

	req := httptest.NewRequest(http.MethodPost,
		"/api/vault/doc?kind=fda-lto&title=LTO+2026&filename=LTO-123+Juan+dela+Cruz.pdf&note=front+page",
		strings.NewReader("a scanned permit"))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/vault/doc = %d: %s", rec.Code, rec.Body)
	}
	doc := decode[licences.VaultDoc](t, rec)
	if doc.Bytes == 0 || doc.SHA256 == "" {
		t.Fatalf("the stored document carries no size or checksum: %+v", doc)
	}

	// Back out again, named by its opaque identifier and nothing else.
	rec = call(t, s, http.MethodGet, "/api/vault/doc?id="+doc.ID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/vault/doc = %d: %s", rec.Code, rec.Body)
	}
	if rec.Body.String() != "a scanned permit" {
		t.Fatalf("the document came back as %q", rec.Body.String())
	}
	disposition := rec.Header().Get("Content-Disposition")
	for _, leak := range []string{"LTO", "123", "Juan", "Cruz"} {
		if strings.Contains(disposition, leak) {
			t.Fatalf("the download filename %q carries %q", disposition, leak)
		}
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("content type = %q, want application/pdf", ct)
	}

	verify := decode[verifyResponse](t, call(t, s, http.MethodGet, "/api/vault/verify?id="+doc.ID, nil))
	if !verify.Matches || !strings.Contains(verify.Note, "not a hash chain") {
		t.Fatalf("verify = %+v, want a match and no tamper-evidence claim", verify)
	}

	// A file changed outside the tool is reported, not hidden.
	target := filepath.Join(store.VaultDir(), doc.StoredName())
	if err := os.WriteFile(target, []byte("a different scan"), 0o600); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	verify = decode[verifyResponse](t, call(t, s, http.MethodGet, "/api/vault/verify?id="+doc.ID, nil))
	if verify.Matches || !strings.Contains(verify.Note, "NOT") {
		t.Fatalf("verify after a change = %+v, want a loud mismatch", verify)
	}

	if rec := call(t, s, http.MethodDelete, "/api/vault/doc?id="+doc.ID, nil); rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/vault/doc = %d: %s", rec.Code, rec.Body)
	}
	if rec := call(t, s, http.MethodGet, "/api/vault/doc?id="+doc.ID, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("GET after delete = %d, want 404", rec.Code)
	}
}

func TestVaultRefusesWhatItWillNotHold(t *testing.T) {
	s, _ := newTestServer(t)
	cases := []struct {
		name   string
		target string
	}{
		{"an executable", "/api/vault/doc?title=setup&filename=setup.exe"},
		{"no extension", "/api/vault/doc?title=scan&filename=scan"},
		{"a licence code that is not a slug", "/api/vault/doc?kind=not+a+slug&filename=scan.pdf"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, c.target, strings.NewReader("x"))
			rec := httptest.NewRecorder()
			s.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s = %d, want 400: %s", c.target, rec.Code, rec.Body)
			}
		})
	}
}

func TestSuggestExpiryOverTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	if rec := call(t, s, http.MethodPost, "/api/preset", nil); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/preset = %d: %s", rec.Code, rec.Body)
	}

	got := decode[suggestResponse](t, call(t, s, http.MethodGet, "/api/suggest-expiry?kind=dti-business-name&issuedOn=2026-03-01", nil))
	if !got.Found || got.Suggested.String() != "2031-02-28" {
		t.Fatalf("suggestion = %+v, want five years", got)
	}

	// The one the tool must refuse to guess.
	got = decode[suggestResponse](t, call(t, s, http.MethodGet, "/api/suggest-expiry?kind=fda-lto&issuedOn=2026-03-01", nil))
	if got.Found {
		t.Fatalf("the tool guessed an LTO expiry: %+v", got)
	}
	if !strings.Contains(got.Note, "no validity period") {
		t.Fatalf("note = %q, want it to say why", got.Note)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	s, _ := newTestServer(t)
	rec := call(t, s, http.MethodPut, "/api/settings", map[string]any{
		"windows":       map[string]int{"noticeDays": 30, "warnDays": 60, "urgentDays": 120},
		"closedDayRule": "later",
		"calendar":      map[string]any{"closedSaturday": false, "closedSunday": true},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/settings = %d: %s", rec.Code, rec.Body)
	}
	got := decode[stateResponse](t, rec)
	if got.Windows.NoticeDays != 120 || got.Windows.UrgentDays != 30 {
		t.Fatalf("the windows were not sorted: %+v", got.Windows)
	}
	if got.ClosedDayRule != licences.MoveLater {
		t.Fatalf("closed-day rule = %q, want later", got.ClosedDayRule)
	}
	if got.Calendar.ClosedSaturday {
		t.Fatal("Saturdays were not reopened")
	}
	if !strings.Contains(got.RuleLabel, "office") {
		t.Fatalf("rule label = %q, want it to say whose choice it is", got.RuleLabel)
	}
}
