// Copyright 2026 Micah Hausler
// SPDX-License-Identifier: Apache-2.0

package sfv

import "testing"

// The fuzz targets check that any successfully parsed input serializes
// without error, and that reparsing the serialized form yields the same
// structure (serialization is canonical).

func FuzzParseItem(f *testing.F) {
	f.Add(`5; foo=bar`)
	f.Add(`"hello world"`)
	f.Add(`:cHJldGVuZCB0aGlzIGlzIGJpbmFyeSBjb250ZW50Lg==:`)
	f.Add(`?1`)
	f.Add(`@1659578233`)
	f.Add(`%"This is intended for display to %c3%bcsers."`)
	f.Add(`4.5`)
	f.Fuzz(func(t *testing.T, s string) {
		item, err := ParseItem(s)
		if err != nil {
			return
		}
		out, err := item.MarshalText()
		if err != nil {
			t.Fatalf("ParseItem(%q) = %#v, but MarshalText failed: %v", s, item, err)
		}
		again, err := ParseItem(string(out))
		if err != nil {
			t.Fatalf("reparsing %q (from %q): %v", out, s, err)
		}
		if !equalParsed(item, again) {
			t.Fatalf("reparse of %q: got %#v, want %#v", out, again, item)
		}
	})
}

func FuzzParseList(f *testing.F) {
	f.Add(`sugar, tea, rum`)
	f.Add(`("foo"; a=1;b=2);lvl=5, ("bar" "baz");lvl=1`)
	f.Add(`abc;a=1;b=2; cde_456, (ghi;jk=4 l);q="9";r=w`)
	f.Fuzz(func(t *testing.T, s string) {
		list, err := ParseList(s)
		if err != nil {
			return
		}
		out, err := list.MarshalText()
		if err != nil {
			t.Fatalf("ParseList(%q) = %#v, but MarshalText failed: %v", s, list, err)
		}
		again, err := ParseList(string(out))
		if err != nil {
			t.Fatalf("reparsing %q (from %q): %v", out, s, err)
		}
		if !equalParsed(list, again) {
			t.Fatalf("reparse of %q: got %#v, want %#v", out, again, list)
		}
	})
}

// FuzzMarshal exercises the construction direction: values built directly
// from fuzzed primitives, never from a parse. Any structure that marshals
// successfully must reparse to an equal structure, and marshaling must be
// canonical (a second marshal of the reparse is byte-identical).
func FuzzMarshal(f *testing.F) {
	f.Add("key", int64(999999999999999), 0.0025, "str\"ing", "tok/en", []byte{0xff}, "dïsplay", true)
	f.Add("*k-2", int64(-1), 1e300, "\x00", "", []byte(nil), "\xff\xfe", false)
	f.Fuzz(func(t *testing.T, key string, n int64, d float64, s, tok string, bin []byte, disp string, tru bool) {
		// A Decimal cannot hold a non-finite or out-of-range value, so those
		// are rejected here rather than at marshal time. Substitute zero so
		// the rest of the structure keeps being exercised.
		dec, err := DecimalFromFloat(d)
		if err != nil {
			dec = Decimal{}
		}
		dict := Dictionary{
			{Key: key, Value: Item{Value: Bool(tru)}},
			{Key: "k", Value: InnerList{
				Items: []Item{
					{Value: Integer(n)},
					{Value: dec},
					{Value: Bytes(bin)},
				},
				Params: Parameters{
					{Key: key, Value: String(s)},
					{Key: "p", Value: Token(tok)},
					{Key: "q", Value: DisplayString(disp)},
				},
			}},
		}
		out, err := dict.MarshalText()
		if err != nil {
			return
		}
		again, err := ParseDictionary(string(out))
		if err != nil {
			t.Fatalf("Marshal(%#v) = %q, which does not reparse: %v", dict, out, err)
		}
		out2, err := again.MarshalText()
		if err != nil {
			t.Fatalf("remarshaling %q: %v", out, err)
		}
		if string(out) != string(out2) {
			t.Fatalf("marshal not canonical: %q, then %q", out, out2)
		}
	})
}

func FuzzParseDictionary(f *testing.F) {
	f.Add(`en="Applepie", da=:w4ZibGV0w6ZydGU=:`)
	f.Add(`a=(1 2), b=3, c=4;aa=bb, d=(5 6);valid`)
	f.Add(`a=?0, b, c; foo=bar`)
	f.Fuzz(func(t *testing.T, s string) {
		dict, err := ParseDictionary(s)
		if err != nil {
			return
		}
		out, err := dict.MarshalText()
		if err != nil {
			t.Fatalf("ParseDictionary(%q) = %#v, but MarshalText failed: %v", s, dict, err)
		}
		again, err := ParseDictionary(string(out))
		if err != nil {
			t.Fatalf("reparsing %q (from %q): %v", out, s, err)
		}
		if !equalParsed(dict, again) {
			t.Fatalf("reparse of %q: got %#v, want %#v", out, again, dict)
		}
	})
}
