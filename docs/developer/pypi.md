# The PyPI format

The format `pypi` ([formats/pypi.md](../spec/formats/pypi.md)) is not registered yet. Package PY-1 built its rule libraries: three leaves
that import only the standard library, `internal/formats/versionkey` and each other, so that the format, its data port and the grading of
`Requires-Python` read a name, a version and a file name one way (R-ARCH-003).

## Files

| File | Responsibility |
|---|---|
| [names/names.go](../../internal/formats/pypi/names/names.go) | A project name's rule and PEP 503's normalized name, `Foo.Bar` → `foo-bar` (R-PYPI-003, Q-PYPI-2) |
| [pep440/version.go](../../internal/formats/pypi/pep440/version.go) | `Parse` by the packaging project's pattern; the normal form (`String`), `Canonical` without trailing zeros (Q-PYPI-3), `Public`, `BaseVersion` |
| [pep440/order.go](../../internal/formats/pypi/pep440/order.go) | `Precedence`, the memcmp-ordered encoding of PEP 440's order; `Compare`; `SortKey`, the stored key of R-API-029 |
| [pep440/specifier.go](../../internal/formats/pypi/pep440/specifier.go) | `ParseSpecifiers`; `Match` (every clause), `Admits` and `Filter` (PEP 440's pre-release rule) |
| [dist/filename.go](../../internal/formats/pypi/dist/filename.go) | The wheel's and the sdist's file name: `Parse`, `ParseFor` a project (Q-PYPI-23), the compressed tag sets, `CompareBuild` (R-PYPI-005) |

## A version's sort key

`Precedence` writes one mark per phase; a lower mark sorts first, so the bytes order as packaging's comparison key does:

| Phase | Lowest | Middle | Highest |
|---|---|---|---|
| Release (epoch first, trailing zeros dropped) | end of the list | a segment | — |
| Pre-release | `.devN` of a plain release | `a`, `b`, `rc` and the number | none |
| Post-release | none | `.postN` | — |
| Development release | `.devN` | none | — |
| Local label | none | the label: alphanumeric segment, then numeric, end first | — |

`SortKey` is `versionkey.Of` over it, so `1.0` and `1.0.0` have one precedence and two keys.

## Tests

Unit, strings only, about 0.2 s for the three packages on the development machine (`darwin/arm64`): the specification's tables
(`TestR_PYPI_003_*`, `TestR_PYPI_004_*`, `TestR_PYPI_005_*`) and the seeds of `FuzzR_PYPI_004_TheNormalFormIsIdempotent`. Agreement with
the packaging project was measured once (formats/pypi.md Q-PYPI-23); it is no test.
