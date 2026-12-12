# The Ollama format

The format `ollama` ([formats/ollama.md](../spec/formats/ollama.md)) keeps and serves Ollama models. Package OL-1 built its frame with the
class `local`, reached by path at `/api/ollama/<project>/<key>/v2/`; an `ollama` client needs the host bound to the repository, which
OL-P1 and OL-2 build. The format imports no sibling: it stands on the platform's upload sessions, item store and package rows
(Q-OLL-1, ADR-380).

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/ollama/format.go) | The descriptor and its facts (folded paths, the registry's error shape, `NoSignatures`), the routes below `v2/` and `Match` |
| [names.go](../../internal/formats/ollama/names.go) | Ollama's grammar of a name, a tag and a digest; folding to lower case (R-OLL-002) |
| [paths.go](../../internal/formats/ollama/paths.go) | The layout `<name>/_manifests/`, `_tags/`, `_blobs/`; `Classify`; the package document `<name>/_tags` |
| [manifest.go](../../internal/formats/ollama/manifest.go), [inspect.go](../../internal/formats/ollama/inspect.go) | The strict reader of a model and of a model list on `internal/formats/untrusted` (R-OLL-004); `Inspect` for kit check 6 |
| [handlers_manifest.go](../../internal/formats/ollama/handlers_manifest.go), [handlers_blob.go](../../internal/formats/ollama/handlers_blob.go) | Reads of manifests and blobs; the manifest push, which checks every reference before it commits (R-OLL-009) |
| [push.go](../../internal/formats/ollama/push.go) | The blob push: a session, the bodyless `POST ?digest=` of the tensor path, a monolithic upload, a mount (R-OLL-008) |
| [hooks.go](../../internal/formats/ollama/hooks.go), [hooks_remove.go](../../internal/formats/ollama/hooks_remove.go) | `OnCommit` writes the rows and the version; `OnItemsRemoved` cascades along the references (R-OLL-005, Q-OLL-19) |
| [view.go](../../internal/formats/ollama/view.go) | The package view: a tag is an unranked version, newest push first (Q-OLL-17) |
| [setup.go](../../internal/formats/ollama/setup.go), [guide/](../../internal/formats/ollama/guide) | The client's snippets and guide; their words on the setup screen come with OL-5 |
| [rows/](../../internal/formats/ollama/rows/rows.go) | The values that cross the data port (leaf) |
| [internal/formatdata/ollama](../../internal/formatdata/ollama/store.go) | The data port over `ollama_manifests` and `ollama_references` ([00240_ollama.sql](../../internal/meta/postgres/migrations/00240_ollama.sql)) |

## A push

```mermaid
sequenceDiagram
    participant C as Ollama
    participant F as Format
    participant U as Upload sessions
    participant H as Hooks (one transaction)
    C->>F: HEAD blobs/<d>
    F-->>C: 404
    C->>F: POST blobs/uploads/ (?digest=, ?mount=&from=)
    F->>U: Start, or Link when held or mounted
    F-->>C: 202 Location, or 201
    C->>F: PATCH parts, PUT ?digest= without a body
    F->>U: Append, Finalize (digest checked)
    F-->>C: 201 Docker-Content-Digest
    C->>F: PUT manifests/<tag>
    F->>F: read the manifest, check every blob and child
    F->>H: commit the manifest item and the tag item
    H->>H: rows, references checked again, version, package.published
    F-->>C: 201
```

A list's children are pushed as blobs before the list; the list's commit writes a row for each child with the child's own references
(Q-OLL-8). The tag item holds the same bytes as the manifest item, so a pull by tag needs one read.

## Removal

`LockRemoval` locks the package before the items go. A removed tag removes its version and, when no other tag names it, the manifest
item; the manifest's removal drops its row unless a kept list names it as a child, and cascades to the blobs and children no other
manifest of the name names. A blob that a kept manifest names is refused with 409 `DENIED`. A removal into the trash keeps every row.

## Tests

| Test | Tier | Data |
|---|---|---|
| `TestR_OLL_002_*`, `TestR_OLL_004_*`, `FuzzR_OLL_004_Parse` | unit | the grammar's table; two recorded manifests of 860 B and about 600 B |
| `TestR_OLL_003_Conformance`, `FuzzR_ARCH_028_Match` | kit on the memory host | the fixture's examples |
| `TestR_OLL_005_*`, `TestR_OLL_008_*`, `TestR_OLL_009_*` | unit on the kit's memory host ([mem_test.go](../../internal/formats/ollama/mem_test.go)) | blobs of a few bytes |

The package runs in about 0.3 s. The integration area `ollamalocal` and the e2e set come with OL-2 and OL-6.
