// Copyright 2026 Micah Hausler
// SPDX-License-Identifier: Apache-2.0

package sfv

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// spec_test.go runs the official test suite from
// https://github.com/httpwg/structured-field-tests, vendored as a git
// submodule under testdata. Run "git submodule update --init" if the tests
// report missing files.

type specTest struct {
	Name       string          `json:"name"`
	Raw        []string        `json:"raw"`
	HeaderType string          `json:"header_type"`
	Expected   json.RawMessage `json:"expected"`
	MustFail   bool            `json:"must_fail"`
	CanFail    bool            `json:"can_fail"`
	Canonical  []string        `json:"canonical"`
}

func loadSpecTests(t *testing.T, pattern string) map[string][]specTest {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no test files match %q; run: git submodule update --init", pattern)
	}
	tests := make(map[string][]specTest)
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var cases []specTest
		if err := json.Unmarshal(data, &cases); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		tests[filepath.Base(file)] = cases
	}
	return tests
}

func TestSpecParsing(t *testing.T) {
	for file, cases := range loadSpecTests(t, "testdata/structured-field-tests/*.json") {
		for _, tc := range cases {
			t.Run(file+"/"+tc.Name, func(t *testing.T) {
				var (
					parsed any
					err    error
				)
				switch tc.HeaderType {
				case "item":
					parsed, err = ParseItem(tc.Raw...)
				case "list":
					parsed, err = ParseList(tc.Raw...)
				case "dictionary":
					parsed, err = ParseDictionary(tc.Raw...)
				default:
					t.Fatalf("unknown header_type %q", tc.HeaderType)
				}
				if tc.MustFail {
					if err == nil {
						t.Fatalf("Parse(%q) succeeded with %v, want error", tc.Raw, parsed)
					}
					return
				}
				if err != nil {
					if tc.CanFail {
						t.Skipf("Parse(%q) failed (allowed): %v", tc.Raw, err)
					}
					t.Fatalf("Parse(%q): %v", tc.Raw, err)
				}

				expected := buildExpected(t, tc.HeaderType, tc.Expected)
				if !equalParsed(parsed, expected) {
					t.Fatalf("Parse(%q) = %#v, want %#v", tc.Raw, parsed, expected)
				}

				canonical := tc.Canonical
				if canonical == nil {
					canonical = tc.Raw
				}
				got, err := marshalParsed(parsed)
				if err != nil {
					t.Fatalf("Marshal(%#v): %v", parsed, err)
				}
				if want := strings.Join(canonical, ", "); string(got) != want {
					t.Fatalf("Marshal(%#v) = %q, want %q", parsed, got, want)
				}
			})
		}
	}
}

func TestSpecSerialization(t *testing.T) {
	for file, cases := range loadSpecTests(t, "testdata/structured-field-tests/serialisation-tests/*.json") {
		for _, tc := range cases {
			t.Run(file+"/"+tc.Name, func(t *testing.T) {
				expected := buildExpected(t, tc.HeaderType, tc.Expected)
				got, err := marshalParsed(expected)
				if tc.MustFail {
					if err == nil {
						t.Fatalf("Marshal(%#v) = %q, want error", expected, got)
					}
					return
				}
				if err != nil {
					t.Fatalf("Marshal(%#v): %v", expected, err)
				}
				if want := strings.Join(tc.Canonical, ", "); string(got) != want {
					t.Fatalf("Marshal(%#v) = %q, want %q", expected, got, want)
				}
			})
		}
	}
}

func marshalParsed(v any) ([]byte, error) {
	switch v := v.(type) {
	case Item:
		return v.MarshalText()
	case List:
		return v.MarshalText()
	case Dictionary:
		return v.MarshalText()
	}
	return nil, fmt.Errorf("unknown structure %T", v)
}

// buildExpected converts the test suite's JSON representation of expected
// values (see the suite's README) into this package's types.
func buildExpected(t *testing.T, headerType string, raw json.RawMessage) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decoding expected value: %v", err)
	}
	switch headerType {
	case "item":
		return buildItem(t, v)
	case "list":
		arr := asArray(t, v)
		var list List
		for _, m := range arr {
			list = append(list, buildMember(t, m))
		}
		return list
	case "dictionary":
		arr := asArray(t, v)
		var dict Dictionary
		for _, m := range arr {
			pair := asArray(t, m)
			if len(pair) != 2 {
				t.Fatalf("dictionary member has %d elements, want 2", len(pair))
			}
			dict = append(dict, DictMember{
				Key:   pair[0].(string),
				Value: buildMember(t, pair[1]),
			})
		}
		return dict
	}
	t.Fatalf("unknown header_type %q", headerType)
	return nil
}

func buildMember(t *testing.T, v any) Member {
	t.Helper()
	pair := asArray(t, v)
	if len(pair) != 2 {
		t.Fatalf("member has %d elements, want 2", len(pair))
	}
	if inner, ok := pair[0].([]any); ok {
		var items []Item
		for _, item := range inner {
			items = append(items, buildItem(t, item))
		}
		return InnerList{Items: items, Params: buildParams(t, pair[1])}
	}
	return buildItem(t, v)
}

func buildItem(t *testing.T, v any) Item {
	t.Helper()
	pair := asArray(t, v)
	if len(pair) != 2 {
		t.Fatalf("item has %d elements, want 2", len(pair))
	}
	return Item{Value: buildBare(t, pair[0]), Params: buildParams(t, pair[1])}
}

func buildParams(t *testing.T, v any) Parameters {
	t.Helper()
	var params Parameters
	for _, p := range asArray(t, v) {
		pair := asArray(t, p)
		if len(pair) != 2 {
			t.Fatalf("parameter has %d elements, want 2", len(pair))
		}
		params = append(params, Parameter{
			Key:   pair[0].(string),
			Value: buildBare(t, pair[1]),
		})
	}
	return params
}

// unrepresentable stands in for an expected value the suite says must fail to
// serialize but that this package refuses at construction instead. Both are a
// refusal to emit the value, which is what must_fail asserts; the only
// difference is how early it happens. Marshaling it fails because
// appendBareItem rejects value types it does not know.
type unrepresentable struct{}

func (unrepresentable) isValue() {}

func buildBare(t *testing.T, v any) Value {
	t.Helper()
	switch v := v.(type) {
	case json.Number:
		s := v.String()
		if strings.ContainsAny(s, ".eE") {
			f, err := v.Float64()
			if err != nil {
				t.Fatal(err)
			}
			// The suite's expected decimals include values carrying more than
			// three fractional digits, which must be rounded, and values out
			// of range, which must be refused. Rounding lives in
			// DecimalFromFloat, so the harness goes through it rather than
			// reimplementing the rule it is meant to be checking.
			//
			// Decoding to a float64 first is safe: every decimal in the suite
			// sits well inside the 15 significant digits a float64 round-trips
			// uniquely, so the value reaching DecimalFromFloat is the one the
			// suite wrote down.
			d, err := DecimalFromFloat(f)
			if err != nil {
				return unrepresentable{}
			}
			return d
		}
		n, err := v.Int64()
		if err != nil {
			t.Fatal(err)
		}
		return Integer(n)
	case string:
		return String(v)
	case bool:
		return Bool(v)
	case map[string]any:
		value := v["value"]
		switch typ := v["__type"]; typ {
		case "token":
			return Token(value.(string))
		case "binary":
			s := value.(string)
			if n := len(s) % 8; n != 0 {
				s += "========"[n:]
			}
			b, err := base32.StdEncoding.DecodeString(s)
			if err != nil {
				t.Fatalf("decoding base32 %q: %v", value, err)
			}
			return Bytes(b)
		case "date":
			n, err := value.(json.Number).Int64()
			if err != nil {
				t.Fatal(err)
			}
			return Date(n)
		case "displaystring":
			return DisplayString(value.(string))
		default:
			t.Fatalf("unknown __type %q", typ)
		}
	}
	t.Fatalf("unknown bare item %#v", v)
	return nil
}

func asArray(t *testing.T, v any) []any {
	t.Helper()
	arr, ok := v.([]any)
	if !ok {
		t.Fatalf("expected JSON array, got %#v", v)
	}
	return arr
}

// equalParsed compares structures without distinguishing nil from empty
// slices, and compares Bytes by content.
func equalParsed(a, b any) bool {
	switch a := a.(type) {
	case Item:
		b, ok := b.(Item)
		return ok && equalItem(a, b)
	case List:
		b, ok := b.(List)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if !equalMember(a[i], b[i]) {
				return false
			}
		}
		return true
	case Dictionary:
		b, ok := b.(Dictionary)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i].Key != b[i].Key || !equalMember(a[i].Value, b[i].Value) {
				return false
			}
		}
		return true
	}
	return false
}

func equalMember(a, b Member) bool {
	switch a := a.(type) {
	case Item:
		b, ok := b.(Item)
		return ok && equalItem(a, b)
	case InnerList:
		b, ok := b.(InnerList)
		if !ok || len(a.Items) != len(b.Items) || !equalParams(a.Params, b.Params) {
			return false
		}
		for i := range a.Items {
			if !equalItem(a.Items[i], b.Items[i]) {
				return false
			}
		}
		return true
	}
	return false
}

func equalItem(a, b Item) bool {
	return equalValue(a.Value, b.Value) && equalParams(a.Params, b.Params)
}

func equalParams(a, b Parameters) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Key != b[i].Key || !equalValue(a[i].Value, b[i].Value) {
			return false
		}
	}
	return true
}

func equalValue(a, b Value) bool {
	if ab, ok := a.(Bytes); ok {
		bb, ok := b.(Bytes)
		return ok && bytes.Equal(ab, bb)
	}
	return a == b
}
