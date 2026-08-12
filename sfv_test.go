// Copyright 2026 Micah Hausler
// SPDX-License-Identifier: Apache-2.0

package sfv

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestUnmarshalText(t *testing.T) {
	var item Item
	if err := item.UnmarshalText([]byte(`5;foo`)); err != nil {
		t.Fatal(err)
	}
	if item.Value != Integer(5) {
		t.Errorf("item.Value = %v, want 5", item.Value)
	}

	var list List
	if err := list.UnmarshalText([]byte(`a, b`)); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Errorf("len(list) = %d, want 2", len(list))
	}

	var dict Dictionary
	if err := dict.UnmarshalText([]byte(`a=1, b=2`)); err != nil {
		t.Fatal(err)
	}
	if len(dict) != 2 {
		t.Errorf("len(dict) = %d, want 2", len(dict))
	}

	for _, u := range []interface{ UnmarshalText([]byte) error }{&item, &list, &dict} {
		if err := u.UnmarshalText([]byte(`$`)); err == nil {
			t.Errorf("%T.UnmarshalText(%q) succeeded, want error", u, `$`)
		}
	}
}

func TestSyntaxErrorOffset(t *testing.T) {
	_, err := ParseList(`a, b, $`)
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("ParseList error = %v, want *SyntaxError", err)
	}
	if se.Offset != 6 {
		t.Errorf("Offset = %d, want 6 (error: %v)", se.Offset, se)
	}
	if want := "sfv: unrecognized item type at offset 6"; se.Error() != want {
		t.Errorf("Error() = %q, want %q", se.Error(), want)
	}
}

func TestGet(t *testing.T) {
	dict, err := ParseDictionary(`a=1, b=(2 3);x=y`)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := dict.Get("missing"); ok {
		t.Error(`Get("missing") found a member`)
	}
	m, ok := dict.Get("b")
	if !ok {
		t.Fatal(`Get("b") not found`)
	}
	inner, ok := m.(InnerList)
	if !ok {
		t.Fatalf(`Get("b") = %T, want InnerList`, m)
	}
	v, ok := inner.Params.Get("x")
	if !ok || v != Token("y") {
		t.Errorf(`Params.Get("x") = %v, %v, want y, true`, v, ok)
	}
	if _, ok := inner.Params.Get("z"); ok {
		t.Error(`Params.Get("z") found a parameter`)
	}
}

func TestDate(t *testing.T) {
	ts := time.Date(2022, 8, 4, 1, 57, 13, 0, time.UTC)
	d := DateOf(ts)
	if d != 1659578233 {
		t.Errorf("DateOf = %d, want 1659578233", d)
	}
	if !d.Time().Equal(ts) {
		t.Errorf("Time() = %v, want %v", d.Time(), ts)
	}
}

func TestParseEmptyFields(t *testing.T) {
	if list, err := ParseList(); err != nil || len(list) != 0 {
		t.Errorf("ParseList() = %v, %v, want empty", list, err)
	}
	if dict, err := ParseDictionary(); err != nil || len(dict) != 0 {
		t.Errorf("ParseDictionary() = %v, %v, want empty", dict, err)
	}
	if _, err := ParseItem(); err == nil {
		t.Error("ParseItem() succeeded, want error")
	}
}

func TestMarshalErrors(t *testing.T) {
	item := func(v Value) Item { return Item{Value: v} }
	tests := []struct {
		name string
		v    interface{ MarshalText() ([]byte, error) }
	}{
		{"integer too large", item(Integer(1_000_000_000_000_000))},
		{"integer too small", item(Integer(-1_000_000_000_000_000))},
		{"decimal NaN", item(Decimal(math.NaN()))},
		{"decimal infinite", item(Decimal(math.Inf(1)))},
		{"decimal out of range", item(Decimal(1e13))},
		{"non-ASCII string", item(String("caf\xc3\xa9"))},
		{"control character in string", item(String("a\x00b"))},
		{"empty token", item(Token(""))},
		{"token bad first character", item(Token("1abc"))},
		{"token bad character", item(Token(`a"b`))},
		{"invalid UTF-8 display string", item(DisplayString("\xff"))},
		{"nil value", item(nil)},
		{"date out of range", item(Date(1_000_000_000_000_000))},
		{"empty parameter key", Item{Value: Integer(1), Params: Parameters{{Key: "", Value: Bool(true)}}}},
		{"uppercase parameter key", Item{Value: Integer(1), Params: Parameters{{Key: "KEY", Value: Bool(true)}}}},
		{"duplicate parameter key", Item{Value: Integer(1), Params: Parameters{
			{Key: "a", Value: Integer(1)}, {Key: "a", Value: Integer(2)},
		}}},
		{"duplicate dictionary key", Dictionary{
			{Key: "a", Value: Item{Value: Integer(1)}},
			{Key: "b", Value: Item{Value: Integer(2)}},
			{Key: "a", Value: Item{Value: Integer(3)}},
		}},
		{"nil dictionary member", Dictionary{{Key: "a"}}},
		{"nil list member", List{nil}},
		{"invalid item in inner list", List{InnerList{Items: []Item{{Value: Token("!")}}}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if out, err := tc.v.MarshalText(); err == nil {
				t.Errorf("MarshalText() = %q, want error", out)
			}
		})
	}
}

var benchSink any

func BenchmarkParseList(b *testing.B) {
	const field = `abc;a=1;b=2; cde_456, (ghi;jk=4 l);q="9";r=w`
	for b.Loop() {
		list, err := ParseList(field)
		if err != nil {
			b.Fatal(err)
		}
		benchSink = list
	}
}

func BenchmarkParseDictionary(b *testing.B) {
	const field = `sig1=("@method" "@authority" "@path");created=1618884475;keyid="test-key-ecc-p256"`
	for b.Loop() {
		dict, err := ParseDictionary(field)
		if err != nil {
			b.Fatal(err)
		}
		benchSink = dict
	}
}

func BenchmarkMarshalDictionary(b *testing.B) {
	dict, err := ParseDictionary(`sig1=("@method" "@authority" "@path");created=1618884475;keyid="test-key-ecc-p256"`)
	if err != nil {
		b.Fatal(err)
	}
	buf := make([]byte, 0, 256)
	b.ResetTimer()
	for b.Loop() {
		out, err := dict.AppendText(buf[:0])
		if err != nil {
			b.Fatal(err)
		}
		benchSink = out
	}
}
