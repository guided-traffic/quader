# Item properties: who reads them, who writes them

Status: built on 2026-12-06 ([storage.md](../spec/storage.md) R-STOR-009, R-STOR-020, R-STOR-021,
[api-and-ui.md](../spec/api-and-ui.md) R-API-026).

The perspective of this page is what a property is in terms of access: who reads the keys and values on a file or folder, who may write
them, what a writer cannot reach, and what the bounds keep a writer from doing to the installation.

## Who reads and who writes

| Fact | Where it holds |
|---|---|
| Whoever reads an item reads its properties: `read` on the item's coordinate, so a repository's visibility level counts as it counts for the item; an anonymous reader of a public repository reads them (the plan's P12) | [files/properties.go](../../internal/files/properties.go) `Properties`; [visibility.md](visibility.md) |
| A write needs `annotate` on the path and, with `recursive`, on every item it changes, decided in the change's transaction before a row changes; the `403` names the path the request named, never an item below it the caller may not read. The count of such a change (`…/properties/reach`) is decided the same way and refused with the same `403` (Q-STOR-51501) | `ChangeProperties`, `PropertiesReach`, [items/properties.go](../../internal/items/properties.go) |
| Properties at deploy need `annotate` besides `deploy`, decided before the body is read: a refusal spools nothing. Through a format's upload the first decision is on what the format authorized by then, the repository where that is nothing; the commit decides again on the package and the path stored, so a grant for other packages sets nothing (Q-ARCH-1581) | [files/deploy.go](../../internal/files/deploy.go) `actions`, [formathost/properties.go](../../internal/formathost/properties.go) `readProperties`, `annotates` |
| The namespaces of Quader and of every format (`quader.`, `npm.`, `oci.`, …) are written by them alone: a client's key there is `422 reserved_property`, in any letter case (`Npm.x`), so no client forges a fact a format states or loses a key to the format's next write. The mark `<format>.unread` and its stamp `<format>.unreadBy` are such keys: who may annotate a file can neither lift the refusal of its copy nor stop its second read (Q-STOR-8750) | [properties.go](../../internal/properties/properties.go) `Reserved`, the catalogue's `PropertyPrefix` |
| A virtual repository is read only; its read decides `read` on the serving member's path as a read through it and asks no upstream | `servingItem`, `servingMember` |
| A Bastion shows and carries no properties ([bastion.md](../spec/bastion.md) Q-BAS-338) | nothing of `item_properties` is in a Bastion's feed or catalogue |
| A property set is an administrator's (`repositories:write-config`); a repository's choice of sets is `manage` on it; reading a repository's sets is `read` on it and answers name, description and keys, and so is the list of every set for a holder of `manage` on a repository (Q-STOR-51500). Which repositories have a set is told on `/api/v1/property-sets` alone, to `repositories:read-config` (Q-STOR-873). A set enforces nothing | [sets.go](../../internal/properties/sets/sets.go), [properties_api.go](../../internal/api/v1/properties_api.go) `repositoryPropertySetList` |
| Every write is audited in its transaction: `artifact.properties_changed` once per request, `artifact.deployed` with the deploy's properties, `property_set.*` | [events_properties.go](../../internal/audit/events_properties.go) |

## Bounds

| Bound | Value | What it keeps |
|---|---|---|
| A key, a value | 255 and 2,400 characters, no control characters (a value may hold a tab); a format's own value is cut there | the index of `item_properties` and the search's `key=value` form |
| A key's characters | none that Unicode marks as not displayed: Cf, Zl and Zp (zero-width characters, bidirectional controls, U+FEFF), every other default-ignorable character, the variation selectors; nor the blank Braille pattern; no space but U+0020, and none at an end; `400` or `422` as for any malformed key, but for the removal of a stored one ([Q-STOR-872](../spec/storage.md#q-stor-872--a-property-key-shows-every-character-it-holds-and-a-reserved-namespace-is-reserved-in-every-letter-case)) | what a reader sees is the whole key |
| A value's bidirectional controls | admitted; each is drawn as a mark with its name, and the control itself is not in the page (`<quader-literal-text>`); an allowed value of a property set holds none, a choice cannot draw a mark ([Q-STOR-80000](../spec/storage.md#q-stor-80000--a-propertys-value-keeps-its-direction-marks-and-the-screens-show-them)) | on a screen a value reads in the order of its characters |
| Values per item | `storage.properties.max_values_per_item`, 1,000 by default | one item's rows; a change past it is rolled back (`422 property_values_exceeded`) |
| Items of a recursive change | `storage.properties.max_recursive_items`, 100,000 by default | one transaction's size; counted before a row is read (`422 property_subtree_too_large`); the count asked beforehand stops there |
| A merge patch's body | `api.max_request_body_bytes` (1 MiB by default) | the request; the event's data keep at most 1,000 keys of 1,000 values |
| The header `Quader-Properties` | the listener's header bound | the request |

## What this does not cover

### H-2812 · A property is as readable as its item, whatever it holds

Component: item properties (R-STOR-020). Subject: every writer of a property and every reader of the item, an anonymous one of a public
repository included. Live today: a value is stored and shown as it was written; nothing looks for a credential in it, and properties have
no visibility of their own. What makes it real: a CI job that writes a token, an internal address or a person's name into a property of a
file in a public or internal repository; every reader of the file reads it, through the API and the file's page. A secret that was written
is removed with `DELETE …/properties?keys=` and rotated; the audit event of the write keeps the value unless the scrub of every event's
data (R-OPS-013) recognised its form, a Quader token or a URL's credentials among them.

### H-5044 · A key in letters of another script can look like one of Quader's

Component: `CheckKey` and `Reserved.Owner` of [properties.go](../../internal/properties/properties.go) (R-STOR-020, Q-STOR-872). Subject:
whoever holds `annotate` on a file, and a person who reads its properties. **Live.** A key whose first letters are Cyrillic, Greek or
full-width can look like `npm.` and is a client's key. So is a key with a character outside the refused set that a font draws as nothing or
has no glyph for, and a key in the composed spelling of a letter beside one in the decomposed spelling: keys are compared by their bytes,
without Unicode normalisation. It forges nothing for a program: formats read their own keys by their bytes, and the file's page lists such
a key with the client's keys, never under **Set by Quader**. What makes it real: a person who judges a file by a key alone in the API's
answer. A table of look-alikes would refuse harmless keys and still miss some; it closes if keys are limited to ASCII.
