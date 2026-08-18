// Copyright 2026 Micah Hausler
// SPDX-License-Identifier: Apache-2.0

package sfv

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// maxMillis bounds a Decimal. The integer component holds at most 12 digits
// and the fractional component at most three, so the largest representable
// value is 999999999999.999, or maxMillis-1 thousandths.
const maxMillis = 1_000_000_000_000_000

// A Decimal is a number with an integer component of at most 12 digits and a
// fractional component of at most three digits, per RFC 9651 Section 3.3.2.
//
// A Decimal stores the value scaled by 1000, so every value it can hold is
// exact and no value it can hold needs rounding to serialize. The zero Decimal
// is 0.0. Decimals are comparable with == and ordered with [Decimal.Compare].
//
// Rounding happens in exactly one place, [DecimalFromFloat]. Text converted by
// [ParseDecimal], and field values parsed by [ParseItem], [ParseList], or
// [ParseDictionary], are already within three decimal places and are carried
// through exactly.
type Decimal struct {
	millis int64
}

// ParseDecimal returns the Decimal represented by s: an optional "-", one to
// twelve integer digits, and optionally "." followed by one to three
// fractional digits.
//
// ParseDecimal never rounds. Text carrying more than three fractional digits
// is an error rather than a value, because dropping a digit is a decision the
// caller should make deliberately with [DecimalFromFloat].
func ParseDecimal(s string) (Decimal, error) {
	rest := s
	neg := false
	if len(rest) > 0 && rest[0] == '-' {
		neg, rest = true, rest[1:]
	}
	intDigits, fracDigits := rest, ""
	if i := strings.IndexByte(rest, '.'); i >= 0 {
		intDigits, fracDigits = rest[:i], rest[i+1:]
		switch {
		case len(fracDigits) == 0:
			return Decimal{}, fmt.Errorf("sfv: decimal %q ends in \".\"", s)
		case len(fracDigits) > 3:
			return Decimal{}, fmt.Errorf("sfv: decimal %q has more than three fractional digits", s)
		case !allDigits(fracDigits):
			return Decimal{}, fmt.Errorf("sfv: decimal %q has a non-digit fractional component", s)
		}
	}
	switch {
	case len(intDigits) == 0:
		return Decimal{}, fmt.Errorf("sfv: decimal %q has no integer component", s)
	case len(intDigits) > 12:
		return Decimal{}, fmt.Errorf("sfv: decimal %q has more than 12 integer digits", s)
	case !allDigits(intDigits):
		return Decimal{}, fmt.Errorf("sfv: decimal %q has a non-digit integer component", s)
	}
	return Decimal{millis: decimalMillis(neg, intDigits, fracDigits)}, nil
}

// MustParseDecimal returns the Decimal represented by s and panics if s is not
// a valid decimal. It is intended for values fixed at compile time.
func MustParseDecimal(s string) Decimal {
	d, err := ParseDecimal(s)
	if err != nil {
		panic(err)
	}
	return d
}

// DecimalFromMillis returns the Decimal equal to m thousandths, so
// DecimalFromMillis(1500) is 1.5. It is the exact inverse of [Decimal.Millis]
// and the way to compute on Decimals without a float:
//
//	sum, err := sfv.DecimalFromMillis(a.Millis() + b.Millis())
func DecimalFromMillis(m int64) (Decimal, error) {
	if m <= -maxMillis || m >= maxMillis {
		return Decimal{}, fmt.Errorf("sfv: %d thousandths is out of range for a decimal", m)
	}
	return Decimal{millis: m}, nil
}

// DecimalFromFloat returns the Decimal nearest to f, rounding the fractional
// component to three decimal places with ties resolved to the even digit, per
// RFC 9651 Section 4.1.5. It reports an error if f is NaN, infinite, or has
// more than 12 integer digits once rounded.
//
// The rounding decision is made on decimal digits, never on f itself. Section
// 4.1.5 defines "equidistant" in base 10, and a binary float cannot hold such
// a tie: 0.5015 is stored as 0.50149999999999994582…, so scaling by 1000
// yields 501.49999999999994, which is below the midpoint rather than on it,
// and rounding ties to even would give 0.501 where the specification requires
// 0.502. The error is far smaller than the 0.5 that rounding to nearest
// tolerates, but a tie has no slack, so any error at all decides it. The bias
// runs both ways: 2.0005 is stored above its midpoint and scales to
// 2000.5000000000002, rounding up to 2.001 where 2.0 is required.
//
// DecimalFromFloat instead rounds the shortest decimal that round-trips to f.
// This is a convention rather than a recovery of the caller's intent, since a
// float64 is a lossy container: 0.5025 and 0.50250000000000000001 are the same
// float64 but have different specified results. The convention is exact for
// every value a Decimal can represent, because 12 integer plus 3 fractional
// digits stays within the 15 significant digits a float64 round-trips
// uniquely, and ambiguous only outside that range.
func DecimalFromFloat(f float64) (Decimal, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Decimal{}, fmt.Errorf("sfv: decimal %v is not a finite number", f)
	}
	// Format 'f' with precision -1 gives the shortest decimal that round-trips
	// to f, and never uses exponent notation.
	s := strconv.FormatFloat(f, 'f', -1, 64)
	neg := s[0] == '-'
	if neg {
		s = s[1:]
	}
	intDigits, fracDigits := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intDigits, fracDigits = s[:i], s[i+1:]
	}
	// The 12-digit limit applies after rounding, but rounding never removes an
	// integer digit, so anything longer than 12 already fails.
	if len(intDigits) > 12 {
		return Decimal{}, fmt.Errorf("sfv: decimal %v is out of range", f)
	}
	// Keep three fractional digits and let the digits past them decide the
	// rounding on their own.
	keep, rest := fracDigits, ""
	if len(fracDigits) > 3 {
		keep, rest = fracDigits[:3], fracDigits[3:]
	}
	third := byte('0') // an absent third digit is a zero, which is even
	if len(keep) == 3 {
		third = keep[2]
	}
	m := decimalMillis(false, intDigits, keep)
	if roundsUp(third, rest) {
		m++
	}
	if m >= maxMillis {
		return Decimal{}, fmt.Errorf("sfv: decimal %v is out of range", f)
	}
	if neg {
		m = -m
	}
	return Decimal{millis: m}, nil
}

// roundsUp reports whether rest, the digits discarded from the fractional
// component, carries the last kept digit upward. third is that kept digit.
// rest is compared against the exact midpoint "5" so that only a true decimal
// tie reaches the ties-to-even branch; any other value is strictly above or
// below the midpoint and decides itself.
func roundsUp(third byte, rest string) bool {
	if len(rest) == 0 || rest[0] < '5' {
		return false
	}
	if rest[0] > '5' {
		return true
	}
	for i := 1; i < len(rest); i++ {
		if rest[i] != '0' {
			return true // past the midpoint, not a tie
		}
	}
	return (third-'0')%2 == 1 // equidistant: move to the even digit
}

// Millis returns the value scaled by 1000, so 1.5 is 1500. It is exact.
func (d Decimal) Millis() int64 { return d.millis }

// Float64 returns the value as a float64. The conversion is lossy for values a
// binary float cannot represent, such as 0.001, but every Decimal survives a
// round trip through [DecimalFromFloat].
func (d Decimal) Float64() float64 { return float64(d.millis) / 1000 }

// String returns the value in the form RFC 9651 Section 4.1.5 specifies, which
// is the same text [Item.MarshalText] produces for it.
func (d Decimal) String() string { return string(appendDecimal(nil, d)) }

// Compare returns -1 if d sorts before e, 0 if they are equal, and +1 if d
// sorts after e. Because it takes and returns plain values, a method
// expression sorts a slice directly:
//
//	slices.SortFunc(ds, sfv.Decimal.Compare)
func (d Decimal) Compare(e Decimal) int {
	switch {
	case d.millis < e.millis:
		return -1
	case d.millis > e.millis:
		return 1
	}
	return 0
}

// decimalMillis converts already-validated digit spans into thousandths.
// intDigits holds at most 12 digits and fracDigits at most three, and both
// must contain only decimal digits. Twelve integer digits scaled by 1000 plus
// three fractional digits is 15 digits, well inside an int64.
func decimalMillis(neg bool, intDigits, fracDigits string) int64 {
	var m int64
	for i := 0; i < len(intDigits); i++ {
		m = m*10 + int64(intDigits[i]-'0')
	}
	m *= 1000
	for i, scale := 0, int64(100); i < len(fracDigits); i, scale = i+1, scale/10 {
		m += int64(fracDigits[i]-'0') * scale
	}
	if neg {
		return -m
	}
	return m
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return true
}
