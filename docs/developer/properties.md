# Item properties and property sets

Key and values on a file or folder ([storage.md R-STOR-020](../spec/storage.md#r-stor-020--item-properties)), set at deploy
([R-STOR-009](../spec/storage.md#r-stor-009--properties-attached-at-deploy-time)), and the administrator's property sets the editor
offers ([R-STOR-021](../spec/storage.md#r-stor-021--property-sets)). The security view is [item-properties.md](../security/item-properties.md).

| What | Where it lives |
|---|---|
| The properties | `item_properties` (migration `00002`), one row per key and value; a format's own keys below its namespace (`npm.`), written by `packages.Writer.SetProperties` |
| The property sets | `property_sets`, `property_set_entries`, `property_set_repositories` (migration `00216_property_sets`) |
| The bounds | `storage.properties.max_values_per_item` (1,000), `storage.properties.max_recursive_items` (100,000), both `# default` |

## The paths of a write

```text
PATCH/DELETE …/properties ──► v1/properties_api.go ──► files.ChangeProperties ──► items.ChangeProperties (one transaction)
                               ParsePatch / ParseKeys     annotate on the path      count ≤ bound, Check: annotate on each item,
                                                          422 virtual, reserved     write rows, values ≤ bound, updated_at, event

PUT /files/…;k=v (header)  ──► rawfiles: CutPathMatrix, ParseHeader ──► files.Deploy: deploy+annotate before the body ─┐
format upload (header)     ──► formathost Spool/Link/commit: ParseHeader, annotate first and on what is stored ────────┴─► CommitSpec.Properties
  /files/ format deploy;k=v, Maven's address;k=v ──► dispatch: CutPathMatrix ──► Request.Matrix, merged by formathost ──┘
                                                                                                                       written after Extra,
                                                                                                                       named in artifact.deployed
```

- **One model, no store** ([internal/properties](../../internal/properties)): `CheckKey`, `CheckValue`, `Reserved` (`quader.` and every
  format's `PropertyPrefix`, read from the catalogue's `Entry.PropertyPrefix`, ADR-335; compared without regard to letter case,
  Q-STOR-872; a removal takes a stored look-alike: `checkStoredKey`, `Change.CheckReserved`), `ParsePatch` (RFC 7396), `ParseKeys`,
  `ParseHeader` (RFC 8941 with RFC 9651 display strings, fuzzed: `FuzzR_STOR_009_Header`), `CutMatrix`, `Merge`.
- **The decisions** ([files/properties.go](../../internal/files/properties.go)): a read decides `read` like the item's description; a
  write decides `annotate` on the path, then on every item of a recursive change inside the store's transaction (`Check`). A virtual
  repository's read takes `servingItem`, as its download does (its own generated item, else `servingMember`: the routing's members, local
  first, then the remotes' caches, each read decided through it, no upstream); its write is `422 not_applicable`. `PropertiesReach` counts
  a recursive change beforehand and shares the change's decision (`mayAnnotate`, `annotateEach`), so the two never disagree.
- **The rows** ([items/properties.go](../../internal/items/properties.go)): `ChangeProperties` counts the subtree before it opens the
  transaction (`CountSubtree`), reads it again inside, skips generated files, removes the named keys and adds the set values in two
  statements for all items, refuses an item past the values bound, and moves `updated_at`. No package's `rev_seq` and no document
  change. `PropertiesReach` counts with `CountSubtreeUpTo`, which stops one past the bound, and reads the rows only below it.
  `deployProperties` is the commit's step.
- **Audit**: `artifact.properties_changed` once per request; `artifact.deployed` names a deploy's properties
  ([events_properties.go](../../internal/audit/events_properties.go)).
- **The sets** ([properties/sets/sets.go](../../internal/properties/sets/sets.go)): create, replace (`If-Match`), delete (`409` while
  assigned), a repository's choice (`AssignRepository`, raising each changed set's revision). Wired in
  [wire_property_sets.go](../../internal/app/wire_property_sets.go).

## The files

| File | Responsibility |
|---|---|
| [properties.go](../../internal/properties/properties.go) | key and value rules, `Set`, `Reserved` and its `422 reserved_property` |
| [patch.go](../../internal/properties/patch.go) | the merge patch, `Change`, the `keys` parameter |
| [header.go](../../internal/properties/header.go) | `Quader-Properties` |
| [matrix.go](../../internal/properties/matrix.go) | matrix parameters of a `/files/` address and of a format's address that declares `MatrixParameters` (`CutPathMatrix`, cut by the dispatcher's `address`), `Merge` |
| [qname/matrix.go](../../internal/qname/matrix.go) | the one cut of matrix parameters from an address (`CutPathMatrix`, `CutAddressMatrix`), which the dispatcher, the raw handler, the rate limiter's challenge, the limits' repository and a Bastion read an address with |
| [files/properties.go](../../internal/files/properties.go) | the read, the write, the virtual read |
| [items/properties.go](../../internal/items/properties.go) | the rows, the bounds, the event |
| [formathost/properties.go](../../internal/formathost/properties.go) | the header on every format's upload, merged with `Request.Matrix` |
| [v1/properties_api.go](../../internal/api/v1/properties_api.go) | the operations of the tag `properties`; a repository's own list and the list of what it can choose answer `RepositoryPropertySet`, without the set's repositories (Q-STOR-873, Q-STOR-51500) |
| [queries/properties.sql](../../internal/meta/postgres/queries/properties.sql) | every statement |

## The screens

| File | Responsibility |
|---|---|
| [properties-api.ts](../../web/src/app/api/properties-api.ts) | the operations for the screens; `mergePatch` of [client.ts](../../web/src/app/api/client.ts) sends a patch without `ETag` |
| [item-properties.ts](../../web/src/app/features/properties/item-properties.ts) | the block **Properties**: read when shown and while seen (`live()`), own keys and **Set by Quader**, `annotate` checked through the session, the read through a virtual holder on `404`; each value a `<quader-literal-text>` ([web-ui.md](web-ui.md)) |
| [properties-dialog.ts](../../web/src/app/features/properties/properties-dialog.ts), [property-rules.ts](../../web/src/app/features/properties/property-rules.ts) | the editor and its rules: rows, the sets' forms and defaults, the merge patch of what changed. `keyProblem` and `reservedPrefixOf` repeat the server's `CheckKey` and `Reserved.Owner`: change both, the hidden characters with [key.cases.json](../../internal/properties/key.cases.json), which both tests read. `directionNote` says which bidirectional controls a value holds, since a field draws none (Q-STOR-80000) |
| [version-properties-act.ts](../../web/src/app/features/properties/version-properties-act.ts) | the block in a version's tab Details, provided at `VERSION_PROPERTIES` of [acts.ts](../../web/src/app/views/acts.ts) by `providePackageActs`; the version's lead file is `PackageFile.lead`, its keys of one file (`fileKeys`, a format's `Descriptor.FileProperties`) left out (Q-UI-2065) |
| [property-sets/](../../web/src/app/features/property-sets/) | **Settings › Property sets** (the list and a set's page, [property-set-model.ts](../../web/src/app/features/property-sets/property-set-model.ts) its draft) and a repository's section **Property sets** |

The file page projects the block into its Details ([repository-file.ts](../../web/src/app/features/repositories/content/repository-file.ts)),
a folder below the root gets a closed Details of its own ([repository-files.ts](../../web/src/app/features/repositories/content/repository-files.ts)),
and a virtual repository's own items get none. The renders seed two sets and the properties of a collection's archive, a folder and an
npm tarball ([properties.ts](../../web/e2e/renders/properties.ts)).

## Tests

| Tier | What | Data | Time |
|---|---|---|---|
| unit `internal/properties` | key and value rules with their look-alikes, reserved namespaces, merge patch, `keys`, header (with the fuzz seeds), matrix | strings | < 1 s |
| integration `test/integration/files` `TestR_STOR_020_ItemProperties` | the API, `recursive` against bounds of 3 items and 5 values, reserved keys, deploy by header and matrix, `annotate` refused, a virtual repository's read and `422`, the count of a recursive change with its bound and its refusals, the property sets, what a repository's own list leaves out and what a manager can choose from; on its stack the deploy by checksum ([files.md](files.md)) | three files of a few bytes | about 1 s |
| web unit `features/properties`, `features/property-sets` | the rules and the merge patch, the block (own and reserved keys, a value's direction marks, no read while closed, no edit without `annotate`, the read through a virtual repository), the editor (a set's key with its default, a reserved key refused, the server's refusal, a folder's `recursive` with its count), the sets' list, a set's page and a repository's section | fixtures | about 2 s |
| dialog states `properties.states.spec.ts` | the editor of a file, of a folder, a reserved key, values with direction marks and the server's refusal, at 390 and 1440 px | fixtures | about 9 s per language |
| renders | `properties-file`, `-folder`, `-version`, `-virtual`, `admin-property-sets`, `admin-property-set-editor`, `repository-settings-property-sets` | the seed's two sets and three items | seven screens of the layout legs |

## What a new format adds

Nothing: the API addresses items by path, the header is read by the format host, and the format's namespace is reserved by declaring
`PropertyPrefix`.
