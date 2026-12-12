# The Helm format

The format `helm` ([formats/helm.md](../spec/formats/helm.md)) serves chart repositories: an `index.yaml`, the archives it names and
ChartMuseum's upload API. It is not registered yet; four leaves read a chart's name, its version and its `Chart.yaml` and write an
index one way for the format, its data port and the remote's parse (HELM-1). They import nothing of the format host. The files come out
of an archive through `internal/formats/chartarchive`, the reader the format `oci` shares (HELM-P2).

```mermaid
flowchart LR
  A["archive .tgz"] --> X["chartarchive.Read: one top directory,<br/>bounds, links not followed"]
  X --> C["Chart.yaml<br/>(requirements.yaml)"]
  C --> L["chart.Load: Helm's YAML 1.1 reading,<br/>validation, bounds"]
  L --> N["names.Check"]
  L --> V["version.Parse"]
  R["rows of a repository"] --> S["index.Sort: by name,<br/>version.Order"]
  S --> W["index.Writer: block YAML,<br/>quoted strings, relative URLs"]
  W --> I["index.yaml"]
```

## Files

| File | Responsibility |
|---|---|
| [names/names.go](../../internal/formats/helm/names/names.go) | The name rule of `helm create` (R-HELM-003): `Check`; `Fold` and `Confused` for the case confusion a store refuses (Q-HELM-3) |
| [version/version.go](../../internal/formats/helm/version/version.go) | Versions through `github.com/Masterminds/semver/v3`, Helm's library (R-HELM-004): `Parse`, `Original`, `Canonical`, `Compare`; `Order`, the index's order (precedence, then the newer upload); `ParseConstraint`, `Admits`; `Select`, the version `helm install --version` takes |
| [chartarchive.go](../../internal/formats/chartarchive/chartarchive.go) | The files at a chart archive's root (R-HELM-005, Q-ARCH-1195): `Read` with the members asked for; `Chart.yaml` and `requirements.yaml` refused above their bounds and the walk Helm's loader agrees with, README and `values.yaml` cut for the format `oci` |
| [chart/chart.go](../../internal/formats/helm/chart/chart.go) | The `Chart.yaml` model (R-HELM-005): `Load` with Helm's validation and the bounds, `*Error` naming the file and the field of the `400`, `ArchiveName`, `CheckFileName` |
| [chart/decode.go](../../internal/formats/helm/chart/decode.go) | Helm's reading of YAML over the YAML module's node tree (Q-HELM-26): YAML 1.1 scalars, a number's text as Helm makes it, keys without regard to case, aliases and merge keys within 100,000 nodes |
| [index/index.go](../../internal/formats/helm/index/index.go) | The index model (`Header`, `Entry`, `Chart`), `ArchiveURL`, `Sort`, `Write` and the streaming `Writer` (R-HELM-006, Q-HELM-7) |
| [index/write.go](../../internal/formats/helm/index/write.go) | An entry's fixed shape in Helm's field order, the quoting every YAML reader takes |

## Tests

| Test | Tier, data | Seconds |
|---|---|---|
| `TestR_HELM_003_*` | unit, strings | under 0.01 |
| `TestR_HELM_004_*` | unit, strings | under 0.01 |
| `TestR_HELM_005_*` | unit, `Chart.yaml` texts of a few lines; one of 128 KiB; an alias bomb of 300 bytes | 0.01 (0.09 with the race detector) |
| `TestR_HELM_005_*`, `TestR_OCI_042_*` of `chartarchive` | unit, archives of 110 to 340 bytes built in the test (the cases at a bound inflate to 64 to 128 KiB) | under 0.01 (0.1 package, 1.3 with the race detector) |
| `TestR_HELM_006_*` | unit, the golden [index.yaml](../../internal/formats/helm/index/testdata/index.yaml) of three charts (3 KiB), its strict decode into a copy of Helm's types, the writer's allocations | 0.01 |

`go test ./internal/formats/helm/index/ -run Golden -update` writes the golden index again. The cases of Helm's YAML reading are what
Helm 4.3.1's own decode returned for the same texts; that run is not a test (it needs Helm's module).
