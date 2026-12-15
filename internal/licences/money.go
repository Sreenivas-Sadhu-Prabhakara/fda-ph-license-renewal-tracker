package licences

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Money in this tool is an int64 count of centavos and never a float. A
// renewal fee of ₱1,055.50 is 105550, the field that holds it is named
// FeeCentavos, and every screen that shows it prints the peso sign. A binary
// float cannot hold 0.10 exactly, and a fee total that is a centavo out is a
// fee total nobody trusts.
//
// The only rounding in the tool happens here, when a figure typed with more
// than two decimal places is read, and it rounds half away from zero — the way
// a person rounds on paper. Nothing else rounds, because nothing else divides.

// MaxCentavos caps one fee at ₱100 million, far beyond any licence fee and low
// enough that a slipped digit is caught before it overflows a total.
const MaxCentavos int64 = 10_000_000_000

// ParsePesos reads an amount in pesos — "1055.50", "1,055.5", "1055" — and
// returns centavos. An empty string is nought rather than an error, because a
// fee the operator has not been assessed yet is a blank box and not a mistake.
func ParsePesos(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ",", "")
	s = strings.ReplaceAll(s, "₱", "")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}

	negative := false
	switch s[0] {
	case '-':
		negative, s = true, s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("%q is not an amount in pesos", raw)
	}

	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if !allDigits(whole) || (hasFrac && !allDigits(frac) && frac != "") {
		return 0, fmt.Errorf("%q is not an amount in pesos", raw)
	}

	pesos, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || pesos > MaxCentavos/100 {
		return 0, fmt.Errorf("%q is larger than this tool will take for a fee", raw)
	}

	centavos := pesos * 100
	if hasFrac && frac != "" {
		// Pad or round the fraction to exactly two places. "5" is fifty
		// centavos; "505" is five and a bit, rounded half away from zero to
		// fifty-one.
		switch {
		case len(frac) == 1:
			frac += "0"
		case len(frac) > 2:
			first, err := strconv.ParseInt(frac[:2], 10, 64)
			if err != nil {
				return 0, fmt.Errorf("%q is not an amount in pesos", raw)
			}
			if frac[2] >= '5' {
				first++
			}
			frac = strconv.FormatInt(first, 10)
			if len(frac) > 2 { // 99 rounded up to 100 carries into the peso
				centavos += 100
				frac = "00"
			}
		}
		part, err := strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%q is not an amount in pesos", raw)
		}
		centavos += part
	}

	if centavos > MaxCentavos {
		return 0, fmt.Errorf("%q is larger than this tool will take for a fee", raw)
	}
	if negative {
		return 0, fmt.Errorf("a licence fee cannot be negative")
	}
	return centavos, nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// FormatPesos renders centavos as pesos with a thousands separator and exactly
// two decimal places, without the sign — the screen adds "₱" so the unit is
// always visible beside the figure.
func FormatPesos(centavos int64) string {
	negative := centavos < 0
	if negative {
		centavos = -centavos
	}
	pesos := centavos / 100
	rest := centavos % 100

	digits := strconv.FormatInt(pesos, 10)
	var grouped strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(r)
	}
	out := fmt.Sprintf("%s.%02d", grouped.String(), rest)
	if negative {
		return "-" + out
	}
	return out
}

// Centavos is an amount of money in centavos, and the type every fee in this
// tool is held in. It reads from JSON as either a number of centavos or a
// string of pesos — "1,055.50" — so the interface can hand the tool exactly
// what somebody typed and the conversion happens in one place, here, rather
// than once in Go and once again in JavaScript.
type Centavos int64

// Pesos renders the amount for a screen, without the sign: every place that
// prints it writes the peso sign itself, so the unit is never left to context.
func (c Centavos) Pesos() string { return FormatPesos(int64(c)) }

// MarshalJSON writes centavos as a plain number, so a data file never loses a
// centavo to a decimal string.
func (c Centavos) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatInt(int64(c), 10)), nil
}

// UnmarshalJSON accepts a number of centavos from the data file, or a string of
// pesos from a form.
func (c *Centavos) UnmarshalJSON(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "null" || trimmed == `""` {
		*c = 0
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return fmt.Errorf("could not read an amount from %s", trimmed)
		}
		parsed, err := ParsePesos(s)
		if err != nil {
			return err
		}
		*c = Centavos(parsed)
		return nil
	}
	// A bare number is centavos. A fractional one is a mistake worth naming:
	// a fee of half a centavo does not exist.
	var n json.Number
	if err := json.Unmarshal(raw, &n); err != nil {
		return fmt.Errorf("could not read an amount from %s", trimmed)
	}
	parsed, err := n.Int64()
	if err != nil {
		return fmt.Errorf("%s is not a whole number of centavos — send pesos as a string such as \"1055.50\"", trimmed)
	}
	*c = Centavos(parsed)
	return nil
}
