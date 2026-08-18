// Copyright 2026 Micah Hausler
// SPDX-License-Identifier: Apache-2.0

package sfv_test

import (
	"fmt"
	"net/http"

	"github.com/micahhausler/sfv"
)

// A field defined as a List can hold Items and Inner Lists, each with
// optional Parameters. Parse it from the header lines, walk the members with
// type switches, and serialize it back to its canonical form.
func Example() {
	h := http.Header{}
	h.Add("Example", `image/webp;q=0.9, ("east" "west");split`)
	h.Add("Example", `text/html`)

	list, err := sfv.ParseList(h.Values("Example")...)
	if err != nil {
		// The field must be ignored, per RFC 9651 Section 4.2.
		panic(err)
	}
	for _, member := range list {
		switch m := member.(type) {
		case sfv.Item:
			q := sfv.MustParseDecimal("1.0")
			if v, ok := m.Params.Get("q"); ok {
				q = v.(sfv.Decimal)
			}
			fmt.Printf("item %v with q=%v\n", m.Value, q)
		case sfv.InnerList:
			fmt.Printf("inner list of %d items\n", len(m.Items))
		}
	}

	canonical, err := list.MarshalText()
	if err != nil {
		panic(err)
	}
	fmt.Println("canonical:", string(canonical))
	// Output:
	// item image/webp with q=0.9
	// inner list of 2 items
	// item text/html with q=1.0
	// canonical: image/webp;q=0.9, ("east" "west");split, text/html
}

func ExampleParseList() {
	list, err := sfv.ParseList(`sugar, tea;organic, rum`)
	if err != nil {
		panic(err)
	}
	for _, member := range list {
		item := member.(sfv.Item)
		fmt.Println(item.Value)
	}
	// Output:
	// sugar
	// tea
	// rum
}

func ExampleParseDictionary() {
	// Dictionary members may be split across multiple field lines.
	dict, err := sfv.ParseDictionary(`rating=1.5, feelings=(joy sadness)`, `b, a=?0`)
	if err != nil {
		panic(err)
	}
	if rating, ok := dict.Get("rating"); ok {
		fmt.Println("rating:", rating.(sfv.Item).Value)
	}
	for _, member := range dict {
		fmt.Println(member.Key)
	}
	// Output:
	// rating: 1.5
	// rating
	// feelings
	// b
	// a
}

func ExampleParseItem() {
	item, err := sfv.ParseItem(`5; foo=bar`)
	if err != nil {
		panic(err)
	}
	switch v := item.Value.(type) {
	case sfv.Integer:
		fmt.Println("integer:", int64(v))
	case sfv.String:
		fmt.Println("string:", string(v))
	}
	foo, _ := item.Params.Get("foo")
	fmt.Println("foo:", foo)
	// Output:
	// integer: 5
	// foo: bar
}

func ExampleDictionary_MarshalText() {
	dict := sfv.Dictionary{
		{Key: "a", Value: sfv.Item{Value: sfv.Bool(true)}},
		{Key: "b", Value: sfv.Item{
			Value:  sfv.Token("jpeg"),
			Params: sfv.Parameters{{Key: "q", Value: sfv.MustParseDecimal("0.5")}},
		}},
		{Key: "c", Value: sfv.InnerList{
			Items: []sfv.Item{{Value: sfv.Integer(1)}, {Value: sfv.Integer(2)}},
		}},
	}
	text, err := dict.MarshalText()
	if err != nil {
		panic(err)
	}
	fmt.Println(string(text))
	// Output:
	// a, b=jpeg;q=0.5, c=(1 2)
}
