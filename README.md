# sfv

[![Go Reference](https://pkg.go.dev/badge/github.com/micahhausler/sfv.svg)](https://pkg.go.dev/github.com/micahhausler/sfv)

*A Go parser and serializer for HTTP Structured Field Values ([RFC 9651](https://www.rfc-editor.org/rfc/rfc9651)).*

Structured Field Values are a typed syntax that newer HTTP fields share, such as [`Priority`](https://www.rfc-editor.org/rfc/rfc9218) and [`Signature-Input`](https://www.rfc-editor.org/rfc/rfc9421).
`sfv` parses a field into a Go type for each kind of value, and writes it back in the exact form the RFC specifies.

Highlights:

- **Tested against the HTTP working group's suite.** The package passes every case in [structured-field-tests](https://github.com/httpwg/structured-field-tests).
- **Exact decimals.** Parsing, comparing, and writing a `Decimal` never goes through a float.
- **No third-party dependencies.** The package imports only the standard library.

## Example

A field is defined as a [Dictionary](https://www.rfc-editor.org/rfc/rfc9651#section-3.2) of keys and values, a [List](https://www.rfc-editor.org/rfc/rfc9651#section-3.1), or a single [Item](https://www.rfc-editor.org/rfc/rfc9651#section-3.3), which is one value with optional parameters.
The specification for each field says which it is, and `ParseDictionary`, `ParseList`, and `ParseItem` read them.

`Priority` is a Dictionary.
This program reads the urgency from a request's `Priority` field, then builds a new value for the field:

```go
package main

import (
	"fmt"
	"net/http"

	"github.com/micahhausler/sfv"
)

func main() {
	h := http.Header{}
	h.Set("Priority", "u=1, i")

	// Parse a field value.
	priority, err := sfv.ParseDictionary(h.Values("Priority")...)
	if err != nil {
		priority = nil // A field that fails to parse is ignored.
	}
	member, _ := priority.Get("u")
	item, _ := member.(sfv.Item)
	urgency, ok := item.Value.(sfv.Integer)
	if !ok || urgency < 0 || urgency > 7 {
		urgency = 3 // The default in RFC 9218.
	}
	fmt.Println("urgency:", urgency)

	// Construct a field value.
	text, err := sfv.Dictionary{
		{Key: "u", Value: sfv.Item{Value: sfv.Integer(2)}},
		{Key: "i", Value: sfv.Item{Value: sfv.Bool(true)}},
	}.MarshalText()
	if err != nil {
		panic(err)
	}
	fmt.Println("Priority:", string(text))
}
```

```
urgency: 1
Priority: u=2, i
```

The sender chooses each value's type, so check it as the example does.
A one-value type assertion such as `item.Value.(sfv.Integer)` panics when the type is different.

## License

[Apache-2.0](LICENSE)
