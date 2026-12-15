package licences

import (
	"encoding/json"
	"testing"
)

func TestParsePesos(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    int64
		wantErr bool
	}{
		{"empty is nought, not an error", "", 0, false},
		{"whole pesos", "1055", 105500, false},
		{"two decimal places", "1055.50", 105550, false},
		{"one decimal place is tenths of a peso", "1055.5", 105550, false},
		{"a thousands separator", "1,055.50", 105550, false},
		{"the peso sign", "₱1,055.50", 105550, false},
		{"nought", "0", 0, false},
		{"a single centavo", "0.01", 1, false},
		{"the classic float trap: ten centavos", "0.10", 10, false},
		{"three decimals round half away from zero", "10.005", 1001, false},
		{"three decimals round down", "10.004", 1000, false},
		{"rounding that carries into the peso", "9.999", 1000, false},
		{"leading and trailing space", "  42.25  ", 4225, false},
		{"a plain decimal point", ".75", 75, false},
		{"words are refused", "about twelve thousand", 0, true},
		{"two decimal points are refused", "1.0.0", 0, true},
		{"a negative fee is refused", "-100", 0, true},
		{"an absurd amount is refused", "999999999999", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParsePesos(c.raw)
			if (err != nil) != c.wantErr {
				t.Fatalf("ParsePesos(%q) error = %v, wantErr %v", c.raw, err, c.wantErr)
			}
			if !c.wantErr && got != c.want {
				t.Fatalf("ParsePesos(%q) = %d centavos, want %d", c.raw, got, c.want)
			}
		})
	}
}

func TestFormatPesos(t *testing.T) {
	cases := []struct {
		centavos int64
		want     string
	}{
		{0, "0.00"},
		{1, "0.01"},
		{10, "0.10"},
		{100, "1.00"},
		{105550, "1,055.50"},
		{100000000, "1,000,000.00"},
		{-2550, "-25.50"},
	}
	for _, c := range cases {
		if got := FormatPesos(c.centavos); got != c.want {
			t.Fatalf("FormatPesos(%d) = %q, want %q", c.centavos, got, c.want)
		}
	}
}

func TestCentavosJSON(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    Centavos
		wantErr bool
	}{
		{"a number is centavos", `105550`, 105550, false},
		{"a string is pesos", `"1055.50"`, 105550, false},
		{"a string with separators", `"1,055.50"`, 105550, false},
		{"an empty string is nought", `""`, 0, false},
		{"null is nought", `null`, 0, false},
		{"a fractional centavo is refused", `105550.5`, 0, true},
		{"nonsense is refused", `"lots"`, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got Centavos
			err := json.Unmarshal([]byte(c.raw), &got)
			if (err != nil) != c.wantErr {
				t.Fatalf("unmarshal %s error = %v, wantErr %v", c.raw, err, c.wantErr)
			}
			if !c.wantErr && got != c.want {
				t.Fatalf("unmarshal %s = %d, want %d", c.raw, got, c.want)
			}
		})
	}

	// Out again it is always a plain number of centavos, so a data file never
	// carries a decimal string that could be re-read differently.
	raw, err := json.Marshal(Centavos(105550))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != "105550" {
		t.Fatalf("marshalled as %s, want 105550", raw)
	}
	if got := Centavos(105550).Pesos(); got != "1,055.50" {
		t.Fatalf("Pesos() = %q, want 1,055.50", got)
	}
}

func TestFeesAreSummedExactly(t *testing.T) {
	// Ten fees of ten centavos are exactly one peso. In binary floats they are
	// not, which is why the whole tool counts centavos.
	rows := make([]Row, 0, 10)
	for i := 0; i < 10; i++ {
		rows = append(rows, Row{Licence: Licence{FeeCentavos: 10}})
	}
	if got := FeesDue(rows); got != 100 {
		t.Fatalf("FeesDue = %d centavos, want 100", got)
	}
	if got := FeesDue(rows).Pesos(); got != "1.00" {
		t.Fatalf("FeesDue reads %q, want 1.00", got)
	}
}
