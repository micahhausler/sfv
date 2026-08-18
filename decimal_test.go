// Copyright 2026 Micah Hausler
// SPDX-License-Identifier: Apache-2.0

package sfv

import (
	"math"
	"slices"
	"testing"
)

// TestDecimalFromFloatRounding covers the rounding of Section 4.1.5.
// "Equidistant" is defined on decimal digits, so an exact decimal tie must be
// resolved on those digits and not through the binary float carrying them. The
// second and third groups below are what separate the two approaches: each is
// an exact tie whose float64 lands just off the midpoint, so scaling by 1000
// and rounding ties to even gets it wrong in one direction or the other.
// See https://github.com/httpwg/structured-field-tests/issues/113.
func TestDecimalFromFloatRounding(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		// Ties whose float64 lands exactly on the midpoint. These are the
		// cases the upstream suite already covers.
		{0.0015, "0.002"},   // third digit odd, rounds up
		{0.0025, "0.002"},   // third digit even, stays
		{-0.0015, "-0.002"}, // sign is a separate path
		{-0.0025, "-0.002"},
		{9.9995, "10.0"}, // carry into the integer component

		// Ties whose float64 lands below the midpoint. Rounding through the
		// float sees a non-tie and rounds down.
		{0.5015, "0.502"},
		{-0.5015, "-0.502"},
		{0.5035, "0.504"},

		// Ties whose float64 lands above the midpoint. Rounding through the
		// float rounds up instead of holding at the even digit.
		{2.0005, "2.0"}, // also step 8, a zero fractional component
		{-2.0005, "-2.0"},
		{2.0045, "2.004"},

		// Non-ties have slack, so both approaches agree.
		{0.0014, "0.001"},
		{0.0016, "0.002"},
		{0.00150001, "0.002"},

		// A value that rounds to zero is no longer negative, so step 5 emits
		// no sign for it.
		{-0.0005, "0.0"},
		{-0.0, "0.0"},

		// Step 9 emits only the significant fractional digits.
		{1.5, "1.5"},
		{1.25, "1.25"},
		{999999999999.999, "999999999999.999"},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			d, err := DecimalFromFloat(tc.in)
			if err != nil {
				t.Fatalf("DecimalFromFloat(%v) error = %v", tc.in, err)
			}
			if got := d.String(); got != tc.want {
				t.Errorf("DecimalFromFloat(%v) = %s, want %s", tc.in, got, tc.want)
			}
		})
	}
}

// Rounding up can push a value past 12 integer digits, and the limit applies
// after rounding, so this must fail even though the input has 12.
func TestDecimalFromFloatRoundsIntoOverflow(t *testing.T) {
	if d, err := DecimalFromFloat(999999999999.9995); err == nil {
		t.Errorf("DecimalFromFloat(999999999999.9995) = %s, want error", d)
	}
	if _, err := DecimalFromFloat(999999999999.999); err != nil {
		t.Errorf("DecimalFromFloat(999999999999.999) error = %v", err)
	}
}

func TestDecimalErrors(t *testing.T) {
	t.Run("from float", func(t *testing.T) {
		for _, f := range []float64{
			math.NaN(), math.Inf(1), math.Inf(-1),
			1e13, -1e13, 1e300,
		} {
			if d, err := DecimalFromFloat(f); err == nil {
				t.Errorf("DecimalFromFloat(%v) = %s, want error", f, d)
			}
		}
	})
	t.Run("from millis", func(t *testing.T) {
		for _, m := range []int64{maxMillis, -maxMillis, math.MaxInt64, math.MinInt64} {
			if d, err := DecimalFromMillis(m); err == nil {
				t.Errorf("DecimalFromMillis(%d) = %s, want error", m, d)
			}
		}
		for _, m := range []int64{0, 1, -1, maxMillis - 1, -(maxMillis - 1)} {
			if _, err := DecimalFromMillis(m); err != nil {
				t.Errorf("DecimalFromMillis(%d) error = %v", m, err)
			}
		}
	})
	t.Run("from text", func(t *testing.T) {
		for _, s := range []string{
			"", "-", ".", "1.", "-1.", ".5", "-.5",
			"1.2345",          // more than three fractional digits
			"1000000000000.0", // more than 12 integer digits
			"1e3", "0x1", "1 ", " 1", "1.5x", "+1.5", "abc", "--1.5",
		} {
			if d, err := ParseDecimal(s); err == nil {
				t.Errorf("ParseDecimal(%q) = %s, want error", s, d)
			}
		}
	})
}

// ParseDecimal never rounds, so the digits it accepts survive exactly.
func TestParseDecimalExact(t *testing.T) {
	tests := []struct {
		in     string
		millis int64
	}{
		{"0", 0},
		{"0.0", 0},
		{"-0.0", 0}, // a signed zero is just zero
		{"1", 1000},
		{"1.5", 1500},
		{"0.001", 1},
		{"0.01", 10},
		{"0.1", 100},
		{"-0.001", -1},
		{"999999999999.999", maxMillis - 1},
		{"-999999999999.999", -(maxMillis - 1)},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			d, err := ParseDecimal(tc.in)
			if err != nil {
				t.Fatalf("ParseDecimal(%q) error = %v", tc.in, err)
			}
			if d.Millis() != tc.millis {
				t.Errorf("ParseDecimal(%q).Millis() = %d, want %d", tc.in, d.Millis(), tc.millis)
			}
		})
	}
}

func TestMustParseDecimalPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustParseDecimal(\"1.2345\") did not panic")
		}
	}()
	MustParseDecimal("1.2345")
}

// The zero Decimal is 0.0, so a Decimal needs no constructor to be usable.
func TestDecimalZeroValue(t *testing.T) {
	var d Decimal
	if d.Millis() != 0 || d.Float64() != 0 || d.String() != "0.0" {
		t.Errorf("zero Decimal = %d millis, %v, %q; want 0, 0, \"0.0\"",
			d.Millis(), d.Float64(), d.String())
	}
	if d != MustParseDecimal("0.0") {
		t.Error("zero Decimal is not equal to 0.0")
	}
}

// Float64 is lossy for values a binary float cannot hold, but every Decimal
// survives a round trip back through DecimalFromFloat.
func TestDecimalFloat64RoundTrip(t *testing.T) {
	for m := int64(-5000); m <= 5000; m++ {
		d, err := DecimalFromMillis(m)
		if err != nil {
			t.Fatal(err)
		}
		back, err := DecimalFromFloat(d.Float64())
		if err != nil {
			t.Fatalf("DecimalFromFloat(%v) error = %v", d.Float64(), err)
		}
		if back != d {
			t.Fatalf("round trip of %s gave %s", d, back)
		}
	}
	// The extremes of the range, where a float64 has the least room to spare.
	for _, m := range []int64{maxMillis - 1, -(maxMillis - 1), 1, -1} {
		d, _ := DecimalFromMillis(m)
		back, err := DecimalFromFloat(d.Float64())
		if err != nil || back != d {
			t.Errorf("round trip of %s gave %s, %v", d, back, err)
		}
	}
}

// Comparison is exact, and unlike a float64 representation it agrees with
// serialization: values that serialize the same compare equal.
func TestDecimalCompare(t *testing.T) {
	a, b := MustParseDecimal("0.5"), MustParseDecimal("0.502")
	if a.Compare(b) != -1 || b.Compare(a) != 1 || a.Compare(a) != 0 {
		t.Errorf("Compare gave %d, %d, %d; want -1, 1, 0",
			a.Compare(b), b.Compare(a), a.Compare(a))
	}

	// A method expression sorts without a closure.
	ds := []Decimal{
		MustParseDecimal("2.0"),
		MustParseDecimal("-0.5"),
		MustParseDecimal("0.001"),
	}
	slices.SortFunc(ds, Decimal.Compare)
	if got := []string{ds[0].String(), ds[1].String(), ds[2].String()}; got[0] != "-0.5" || got[1] != "0.001" || got[2] != "2.0" {
		t.Errorf("SortFunc gave %v", got)
	}

	// 0.1+0.2 and 0.3 are different float64 values but the same decimal, so
	// they must compare equal once constructed.
	x, err := DecimalFromFloat(0.1 + 0.2)
	if err != nil {
		t.Fatal(err)
	}
	if y := MustParseDecimal("0.3"); x != y {
		t.Errorf("DecimalFromFloat(0.1+0.2) = %s, want %s", x, y)
	}
}
