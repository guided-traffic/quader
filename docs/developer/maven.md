# The Maven format

The format `maven` ([formats/maven.md](../spec/formats/maven.md)) will serve Maven repositories in the Maven 2 layout. Built so far are its
rule libraries (MVN-1): five leaves under `internal/formats/maven/` that read a path, a version, a POM and a JAR, and write the
`maven-metadata.xml` documents, the way Maven and Maven Resolver do, so that the format, its data port and its adapters read them one way.
They import `internal/formats/versionkey`, `internal/formats/untrusted`, the standard library and each other, no new module, and declare
themselves leaves in [layers.go](../../internal/archtest/layers.go).

```mermaid
flowchart LR
  P["PUT g/a/v/file"] --> L["layout.Parse:<br/>coordinates, build, classifier, extension"]
  L --> V["version.Check, Compare, SortKey"]
  L --> POM["pom.Read, Coordinates:<br/>the parent's, own properties"]
  L --> J["jar.Open: Plugin (goalPrefix),<br/>ClassVersion (Java)"]
  V --> M["metadata.Render:<br/>artifact, snapshot version, group"]
  J --> M
```

| File | Responsibility |
|---|---|
| [version/version.go](../../internal/formats/maven/version/version.go) | `Check` (1 to 128 bytes of `A-Za-z0-9._+-`, not ending in `.`); `Base`, `IsSnapshot`, `IsPrerelease`; `Order`, Maven Resolver's comparison; `Compare` and `Sort`, the order with a tie broken by the text (Q-MVN-4) (R-MVN-004) |
| [version/generic.go](../../internal/formats/maven/version/generic.go) | The port of Resolver 2.0.27's `GenericVersion`: the tokenizer, the items (number, qualifier, string, `min`, `max`), the trimmed padding and the comparison |
| [version/sortkey.go](../../internal/formats/maven/version/sortkey.go) | `SortKey`, the stored key of R-API-029: bytes whose order is `Compare`'s, the padding's sign read ahead per position |
| [version/ranges.go](../../internal/formats/maven/version/ranges.go) | `ParseRange`, `ParseConstraint` and `Contains`: Resolver's ranges and their union, `[1.2.*]` included (R-MVN-023, R-MVN-024) |
| [layout/layout.go](../../internal/formats/maven/layout/layout.go) | `Parse` of a path below the root and `Path.String`, its inverse: a file with `Coordinates`, `Build`, classifier and extension, a base-version name, a document by every level its folder can be, a signature and a checksum file; `ParseBuild` of a stamp (R-MVN-003, R-MVN-008) |
| [pom/pom.go](../../internal/formats/maven/pom/pom.go) | `Read` within untrusted's XML bounds, ISO-8859-1 and US-ASCII read as UTF-8 (Q-MVN-26); `Coordinates`, the parent's applied; `Resolve`, `${…}` from the POM alone, bounded by steps, depth and length (R-MVN-007) |
| [metadata/metadata.go](../../internal/formats/maven/metadata/metadata.go) | `Render` of the three levels from what the rows hold, `latest` and `release` (Q-MVN-11), the newest build per file kind (Q-MVN-10), one plugin per prefix; `Newest`, the file a base-version name reads (R-MVN-008, R-MVN-010) |
| [jar/jar.go](../../internal/formats/maven/jar/jar.go) | `Open` over untrusted's zip reader; `Plugin`, `META-INF/maven/plugin.xml`'s `goalPrefix` (Q-MVN-12); `ClassVersion`, the highest of the first 64 classes outside `META-INF/versions/` and without `module-info.class`, eight bytes inflated of each (Q-MVN-20, Q-MVN-25) |

**What is Maven's and what is Quader's.** The order, the ranges, the stamp, the layout and the document's bytes are Maven's: the version
leaf is checked against Resolver 2.0.27 itself, and the golden documents are what Maven 3.10.3's `MetadataXpp3Writer` writes when its
strict reader has read them (both run once, on 2026-12-13, outside the tests). Quader's own: the tie of two strings Maven calls equal
(Q-MVN-4); a group folder without a dot and a build's version refused as a folder (R-MVN-003); `latest` and `release` from the rows
(Q-MVN-11); an element of a POM's identity given twice refused; `module-info.class` not read (Q-MVN-25).

**Errors.** Each leaf returns errors under its own `ErrInvalid` (`layout.ErrInvalidPath` for a path, `metadata.ErrEmpty` for a level with
nothing to list); a bound of untrusted's readers is in the chain too (`untrusted.IsTooLarge`, `untrusted.IsRefused`). MVN-2 maps them to
one line of `text/plain` (Q-MVN-22).

## Tests

| Tier | Package: what | Data | Package seconds (measured 2026-12-13; in parentheses as `make test` runs it, with `-race` and coverage) |
|---|---|---|---|
| Unit | `maven/version`: 1,184 pairs of Resolver's and ComparableVersion's own tests both ways, with the sort key of each; 1,000 generated versions, their keys against `Compare`; ranges (`TestR_MVN_004_*`) | strings | 0.2 (1.6) |
| Unit | `maven/layout`: paths of every kind, refused paths, stamps (`TestR_MVN_003_*`, `TestR_MVN_008_*`) | strings | 0.1 (1.1) |
| Unit | `maven/pom`: a dozen POMs inline; an entity, 65 levels, a POM past 1 MiB, properties doubling 40 times (`TestR_MVN_007_*`) | POMs of under 2 KiB, one of 1 MiB | 0.1 (1.1) |
| Unit | `maven/metadata`: three golden documents in `testdata/` (`-update` writes them), the same rows in another order, Maven's model mirrored (`TestR_MVN_010_*`, `TestR_MVN_008_*`) | three documents of 0.5 to 1.2 KiB | 0.1 (1.1) |
| Unit | `maven/jar`: JARs built in the test, the plugin's 729 bytes; a ZIP bomb's declared 3 GiB, a ratio and a descriptor past their bounds (`TestR_MVN_023_*`, `TestR_MVN_010_*`) | JARs of 0.2 to 8.6 KiB | 0.1 (1.1) |
