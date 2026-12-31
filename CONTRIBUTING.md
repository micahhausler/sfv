# Contributing

## Conformance

The full [httpwg/structured-field-tests](https://github.com/httpwg/structured-field-tests) suite is a git submodule under `testdata/` and runs as part of `go test`.
All tests pass, including the optional (`can_fail`) cases.
Fuzz targets check that every parsed value serializes to a canonical form that reparses to the same structure.

To run the tests:

```sh
git submodule update --init
go test ./...
```
