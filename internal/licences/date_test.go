package licences

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    Date
		wantErr bool
	}{
		{"empty is the zero date, not an error", "", Date{}, false},
		{"whitespace is the zero date", "   ", Date{}, false},
		{"an ordinary day", "2026-12-15", NewDate(2026, time.December, 15), false},
		{"the last day of a leap February", "2028-02-29", NewDate(2028, time.February, 29), false},
		{"29 February in an ordinary year is refused", "2027-02-29", Date{}, true},
		{"30 February is refused", "2026-02-30", Date{}, true},
		{"31 April is refused", "2026-04-31", Date{}, true},
		{"month 13 is refused", "2026-13-01", Date{}, true},
		{"day 0 is refused", "2026-01-00", Date{}, true},
		{"a Philippine written date is refused", "15/12/2026", Date{}, true},
		{"a time is refused", "2026-12-15T00:00:00Z", Date{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseDate(c.raw)
			if (err != nil) != c.wantErr {
				t.Fatalf("ParseDate(%q) error = %v, wantErr %v", c.raw, err, c.wantErr)
			}
			if !c.wantErr && got != c.want {
				t.Fatalf("ParseDate(%q) = %v, want %v", c.raw, got, c.want)
			}
		})
	}
}

func TestDateJSONRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want Date
	}{
		{"an ISO string", `"2026-12-31"`, NewDate(2026, time.December, 31)},
		{"an empty string is the zero date", `""`, Date{}},
		{"an older build's object form", `{"year":2026,"month":12,"day":31}`, NewDate(2026, time.December, 31)},
		{"an older build's zero object", `{"year":0,"month":0,"day":0}`, Date{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got Date
			if err := json.Unmarshal([]byte(c.raw), &got); err != nil {
				t.Fatalf("unmarshal %s: %v", c.raw, err)
			}
			if got != c.want {
				t.Fatalf("unmarshal %s = %v, want %v", c.raw, got, c.want)
			}
		})
	}

	// The zero date must come back out as "" and not as 0000-00-00, which no
	// date input will take.
	raw, err := json.Marshal(Date{})
	if err != nil {
		t.Fatalf("marshal zero date: %v", err)
	}
	if string(raw) != `""` {
		t.Fatalf("zero date marshalled as %s, want \"\"", raw)
	}
}

func TestDaysBetween(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want int
	}{
		{"the same day", "2026-12-15", "2026-12-15", 0},
		{"the next day", "2026-12-15", "2026-12-16", 1},
		{"the day before", "2026-12-15", "2026-12-14", -1},
		{"across a leap February", "2028-02-01", "2028-03-01", 29},
		{"across an ordinary February", "2027-02-01", "2027-03-01", 28},
		{"a whole ordinary year", "2026-01-01", "2027-01-01", 365},
		{"a whole leap year", "2028-01-01", "2029-01-01", 366},
		{"the mayor's permit gap: 31 December to 20 January", "2026-12-31", "2027-01-20", 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := DaysBetween(MustParseDate(c.a), MustParseDate(c.b))
			if got != c.want {
				t.Fatalf("DaysBetween(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
			}
		})
	}

	if got := DaysBetween(Date{}, MustParseDate("2026-01-01")); got != 0 {
		t.Fatalf("DaysBetween from the zero date = %d, want 0", got)
	}
}

func TestAddMonthsClampsIntoShorterMonths(t *testing.T) {
	cases := []struct {
		name   string
		from   string
		months int
		want   string
	}{
		{"31 January plus one month is the end of February", "2026-01-31", 1, "2026-02-28"},
		{"31 January plus one month in a leap year", "2028-01-31", 1, "2028-02-29"},
		{"29 February plus twelve months clamps to the 28th", "2028-02-29", 12, "2029-02-28"},
		{"31 March plus one month is 30 April", "2026-03-31", 1, "2026-04-30"},
		{"an ordinary twelve months", "2026-06-15", 12, "2027-06-15"},
		{"sixty months, the DTI business name period", "2026-07-04", 60, "2031-07-04"},
		{"thirty-six months, a PRC cycle", "2026-07-04", 36, "2029-07-04"},
		{"going back a month", "2026-03-31", -1, "2026-02-28"},
		{"back across a year boundary", "2026-01-15", -13, "2024-12-15"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := AddMonths(MustParseDate(c.from), c.months)
			if got.String() != c.want {
				t.Fatalf("AddMonths(%s, %d) = %s, want %s", c.from, c.months, got, c.want)
			}
		})
	}
}

func TestExpiryFrom(t *testing.T) {
	cases := []struct {
		name     string
		issued   string
		months   int
		want     string
		wantZero bool
	}{
		{"one January, twelve months, runs to the end of December", "2026-01-01", 12, "2026-12-31", false},
		{"mid-month, twelve months, the day before the anniversary", "2026-06-15", 12, "2027-06-14", false},
		{"31 January, one month, runs to the end of February", "2026-01-31", 1, "2026-02-28", false},
		{"31 January, one month, leap year", "2028-01-31", 1, "2028-02-29", false},
		{"five years, the DTI period", "2026-03-10", 60, "2031-03-09", false},
		{"no period means no answer", "2026-03-10", 0, "", true},
		{"a negative period means no answer", "2026-03-10", -12, "", true},
		{"no issue date means no answer", "", 12, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var issued Date
			if c.issued != "" {
				issued = MustParseDate(c.issued)
			}
			got := ExpiryFrom(issued, c.months)
			if c.wantZero {
				if !got.Zero() {
					t.Fatalf("ExpiryFrom(%s, %d) = %s, want the zero date", c.issued, c.months, got)
				}
				return
			}
			if got.String() != c.want {
				t.Fatalf("ExpiryFrom(%s, %d) = %s, want %s", c.issued, c.months, got, c.want)
			}
		})
	}
}

func TestEndOfYearAndDaysInMonth(t *testing.T) {
	if got := EndOfYear(MustParseDate("2026-10-02")).String(); got != "2026-12-31" {
		t.Fatalf("EndOfYear = %s, want 2026-12-31", got)
	}
	if got := EndOfYear(Date{}); !got.Zero() {
		t.Fatalf("EndOfYear of the zero date = %s, want the zero date", got)
	}
	if got := DaysInMonth(2028, time.February); got != 29 {
		t.Fatalf("February 2028 has %d days, want 29", got)
	}
	if got := DaysInMonth(2027, time.February); got != 28 {
		t.Fatalf("February 2027 has %d days, want 28", got)
	}
}

func TestLongAndString(t *testing.T) {
	if got := MustParseDate("2027-01-20").Long(); got != "20 January 2027" {
		t.Fatalf("Long = %q, want \"20 January 2027\"", got)
	}
	if got := (Date{}).String(); got != "" {
		t.Fatalf("the zero date prints as %q, want empty", got)
	}
	if got := (Date{}).Long(); got != "(no date recorded)" {
		t.Fatalf("the zero date reads as %q, want the no-date note", got)
	}
}
