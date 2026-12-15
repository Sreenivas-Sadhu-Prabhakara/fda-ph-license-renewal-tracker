package licences

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// This tool does not send anything. It cannot: it makes no outbound network
// call of any kind, and it has no mail server, no gateway and no account.
//
// What it does is PREPARE the message — the subject, the body, the dates, the
// office — and hand back a mailto: or sms: link. You tap the link, your own
// mail or messaging app opens with the message already written, and you press
// send. The tool then shows the reminder as PREPARED. It only ever shows one
// as SENT because you came back and said you sent it, and the screen keeps the
// two words apart, because a tracker that shows an unsent reminder as sent is
// worse than no tracker at all.

// Channel is how a prepared reminder is meant to leave — by the operator's own
// hand, either way.
type Channel string

const (
	ByEmail Channel = "email"
	BySMS   Channel = "sms"
)

// Label is how a channel is written in the interface.
func (c Channel) Label() string {
	switch c {
	case ByEmail:
		return "email"
	case BySMS:
		return "SMS"
	default:
		return string(c)
	}
}

// ParseChannel reads a channel, defaulting a blank one to email.
func ParseChannel(raw string) (Channel, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(ByEmail):
		return ByEmail, nil
	case string(BySMS):
		return BySMS, nil
	default:
		return "", fmt.Errorf("%q is not a channel: use email or sms", raw)
	}
}

// MaxReminders caps the prepared-reminder log.
const MaxReminders = 500

// maxSMSBody keeps a prepared text message to something a phone will carry
// without silently truncating the important part. The licence and the date come
// first for exactly that reason.
const maxSMSBody = 320

// Reminder is one prepared message. It is a record of something written, not of
// something sent.
type Reminder struct {
	ID      string  `json:"id"`
	Kind    Kind    `json:"kind"`
	Label   string  `json:"label"`
	Channel Channel `json:"channel"`
	To      string  `json:"to"`
	Subject string  `json:"subject"`
	Body    string  `json:"body"`
	// Link is the mailto: or sms: URL for the operator to tap. Nothing opens
	// it but them.
	Link       string `json:"link"`
	PreparedOn Date   `json:"preparedOn"`
	// AsOf is the day the dashboard was read to write it, which is not always
	// the day it was prepared.
	AsOf Date `json:"asOf"`
	// Draft marks a reminder written from a row whose figures nobody has
	// confirmed. The words DRAFT are in the message itself as well, so the
	// person who receives it knows too.
	Draft bool `json:"draft"`
	// Sent is the operator's own assertion that they sent it, and nothing else.
	Sent   bool `json:"sent"`
	SentOn Date `json:"sentOn"`
}

// State is the phrase the screen prints, and the distinction the whole file
// exists to keep: prepared, or sent because the operator said so.
func (r Reminder) State() string {
	if r.Sent {
		return "sent (you marked it so)"
	}
	return "prepared, not sent"
}

// MarshalJSON carries State out with the rest, so the interface cannot word
// the prepared-versus-sent distinction differently from the tool.
func (r Reminder) MarshalJSON() ([]byte, error) {
	type plain Reminder // avoids recursing into this method
	return json.Marshal(struct {
		plain
		State string `json:"state"`
	}{plain: plain(r), State: r.State()})
}

// newID is an opaque identifier. It carries nothing about the licence, the
// business or the person — no number, no name, no date — because an identifier
// ends up in a URL and in a filename.
func newID() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("could not generate an identifier: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// PrepareReminder writes the message for one licence. It never sends it and it
// never opens the link.
func PrepareReminder(row Row, holder Holder, channel Channel, asOf Date) (Reminder, error) {
	to := strings.TrimSpace(holder.Email)
	if channel == BySMS {
		to = strings.TrimSpace(holder.Mobile)
	}
	if to == "" {
		return Reminder{}, fmt.Errorf("there is no %s address recorded to prepare this for — put one in Settings first", channel.Label())
	}
	id, err := newID()
	if err != nil {
		return Reminder{}, err
	}

	l := row.Licence
	out := Reminder{
		ID:         id,
		Kind:       l.Kind,
		Label:      l.Label,
		Channel:    channel,
		To:         to,
		PreparedOn: Today(),
		AsOf:       asOf,
		Draft:      row.Status.Draft,
	}

	out.Subject = reminderSubject(row)
	if channel == BySMS {
		out.Body = smsBody(row)
		// sms: links differ between platforms over whether the first parameter
		// is ? or &; "?&body=" is the form both accept.
		out.Link = "sms:" + url.PathEscape(to) + "?&body=" + url.QueryEscape(out.Body)
		return out, nil
	}
	out.Body = emailBody(row, holder)
	out.Link = "mailto:" + url.PathEscape(to) +
		"?subject=" + url.QueryEscape(out.Subject) +
		"&body=" + url.QueryEscape(out.Body)
	return out, nil
}

func reminderSubject(row Row) string {
	prefix := ""
	if row.Status.Draft {
		prefix = "[DRAFT — figures not confirmed] "
	}
	l := row.Licence
	switch row.Status.Level {
	case LevelLapsed:
		return fmt.Sprintf("%sLAPSED: %s expired %s", prefix, l.Label, l.ExpiresOn)
	case LevelUnknown:
		return fmt.Sprintf("%sNo expiry date recorded: %s", prefix, l.Label)
	case LevelPerpetual:
		return fmt.Sprintf("%s%s — does not expire", prefix, l.Label)
	default:
		return fmt.Sprintf("%sRenewal due: %s expires %s", prefix, l.Label, l.ExpiresOn)
	}
}

func smsBody(row Row) string {
	l := row.Licence
	var b strings.Builder
	if row.Status.Draft {
		b.WriteString("DRAFT. ")
	}
	switch row.Status.Level {
	case LevelLapsed:
		fmt.Fprintf(&b, "LAPSED: %s expired %s (%s ago).", l.Label, l.ExpiresOn, plural(row.Status.DaysLapsed, "day", "days"))
	case LevelUnknown:
		fmt.Fprintf(&b, "%s has no expiry date on the register — check the paper.", l.Label)
	default:
		fmt.Fprintf(&b, "%s expires %s (%s).", l.Label, l.ExpiresOn, row.Status.Label)
	}
	if !row.Status.LodgeBy.On.Zero() {
		fmt.Fprintf(&b, " Lodge by %s at %s.", row.Status.LodgeBy.On, l.Authority)
	}
	if row.Status.RenewalFiled {
		fmt.Fprintf(&b, " Renewal lodged %s, not yet granted.", row.Status.FiledOn)
	}
	out := b.String()
	if len([]rune(out)) > maxSMSBody {
		out = string([]rune(out)[:maxSMSBody-1]) + "…"
	}
	return out
}

func emailBody(row Row, holder Holder) string {
	l := row.Licence
	var b strings.Builder

	if row.Status.Draft {
		b.WriteString("DRAFT — this reminder was written from a row whose figures have not been confirmed with the issuing office.\n")
		b.WriteString("Do not act on the dates below until they have been: " + joinList(row.Status.DraftWhy) + ".\n\n")
	}
	if holder.Name != "" {
		fmt.Fprintf(&b, "%s\n", holder.Name)
	}
	fmt.Fprintf(&b, "Licence: %s\n", l.Label)
	fmt.Fprintf(&b, "Issued by: %s\n", l.Authority.Label())
	if l.Office != "" {
		fmt.Fprintf(&b, "Office: %s\n", l.Office)
	}
	if l.Number != "" {
		fmt.Fprintf(&b, "Number: %s\n", l.Number)
	}
	if !l.ExpiresOn.Zero() {
		fmt.Fprintf(&b, "Expires: %s (%s)\n", l.ExpiresOn.Long(), l.ExpiresOn)
	} else {
		b.WriteString("Expires: NO DATE RECORDED — this is not the same as being in order\n")
	}
	fmt.Fprintf(&b, "Where it stands as of %s: %s\n", row.AsOf, row.Status.Label)

	if !row.Status.LodgeBy.On.Zero() {
		fmt.Fprintf(&b, "\nLodge the renewal by: %s", row.Status.LodgeBy.On.Long())
		if row.Status.LodgeBy.Moved {
			fmt.Fprintf(&b, "\n  (%s)", row.Status.LodgeBy.Why)
		}
		fmt.Fprintf(&b, "\n  Working days left to do it: %d\n", row.Status.WorkingDaysToLodge)
	}
	if row.Status.RenewalFiled {
		fmt.Fprintf(&b, "\nA renewal was lodged on %s and has not been granted. Lodging does not by itself extend a licence.\n", row.Status.FiledOn.Long())
	}
	if l.FeeCentavos > 0 {
		fmt.Fprintf(&b, "\nFee recorded on the register: PHP %s (what you entered, not an assessment)\n", l.FeeCentavos.Pesos())
	}

	if row.ReadyOf > 0 {
		fmt.Fprintf(&b, "\nRenewal checklist: %d of %d done\n", row.Ready, row.ReadyOf)
		for _, item := range l.Checklist {
			mark := "[ ]"
			if item.Done {
				mark = "[x]"
			}
			fmt.Fprintf(&b, "  %s %s\n", mark, item.Text)
		}
	}

	b.WriteString("\nWhy this tool says what it says:\n")
	for _, line := range row.Status.Explain {
		fmt.Fprintf(&b, "  - %s\n", line)
	}

	b.WriteString("\n--\nPrepared by the FDA-PH Licence & Renewal Tracker, running on your own machine.\n")
	b.WriteString("It sent nothing: you are sending this. Confirm every date with the office named above.\n")
	return b.String()
}

// PrepareReminders writes one message per licence due inside a window, and
// records every one of them as prepared. It returns what it wrote so the
// interface can show the links.
func (r *Register) PrepareReminders(asOf Date, days int, channel Channel) ([]Reminder, error) {
	rows := r.DueWithin(asOf, days)
	if len(rows) == 0 {
		return nil, fmt.Errorf("nothing on the register falls due within %s of %s, and nothing is lapsed — there is no reminder to write. That is only as true as what you have entered", plural(days, "day", "days"), asOf)
	}
	out := make([]Reminder, 0, len(rows))
	for _, row := range rows {
		reminder, err := PrepareReminder(row, r.Holder, channel, asOf)
		if err != nil {
			return nil, err
		}
		out = append(out, reminder)
	}
	r.Reminders = append(r.Reminders, out...)
	r.normaliseReminders()
	return out, nil
}

// MarkReminderSent records the operator's own assertion that they sent one.
// Nothing else can set it, and the tool never sets it by itself.
func (r *Register) MarkReminderSent(id string, on Date, sent bool) error {
	for i := range r.Reminders {
		if r.Reminders[i].ID != id {
			continue
		}
		if !sent {
			r.Reminders[i].Sent = false
			r.Reminders[i].SentOn = Date{}
			return nil
		}
		if on.Zero() {
			on = Today()
		}
		if err := boundYear(on, "sent date"); err != nil {
			return err
		}
		r.Reminders[i].Sent = true
		r.Reminders[i].SentOn = on
		return nil
	}
	return fmt.Errorf("no prepared reminder has that identifier")
}

// ForgetReminders drops the prepared-reminder log.
func (r *Register) ForgetReminders() int {
	n := len(r.Reminders)
	r.Reminders = []Reminder{}
	return n
}

// normaliseReminders keeps the log newest-first and inside its cap.
func (r *Register) normaliseReminders() {
	kept := make([]Reminder, 0, len(r.Reminders))
	seen := map[string]bool{}
	for _, reminder := range r.Reminders {
		if reminder.ID == "" || seen[reminder.ID] {
			continue
		}
		seen[reminder.ID] = true
		kept = append(kept, reminder)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if !kept[i].PreparedOn.Equal(kept[j].PreparedOn) {
			return kept[j].PreparedOn.Before(kept[i].PreparedOn)
		}
		return kept[i].Label < kept[j].Label
	})
	if len(kept) > MaxReminders {
		kept = kept[:MaxReminders]
	}
	r.Reminders = kept
}
