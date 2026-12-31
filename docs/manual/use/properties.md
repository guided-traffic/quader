# Properties

A property is a key with one or more values on a file or folder, which your builds and reviews set and read.

```mermaid
flowchart LR
  accTitle: Where properties come from
  accDescr: A CI job sets properties when it uploads a file, through the header Quader-Properties or matrix parameters, or later through the properties API; a person changes them in the API. Quader and the formats write their own keys below reserved namespaces. Whoever reads the file reads its properties.
  D["Upload with properties"] --> F["File or folder"]
  A["Properties API"] --> F
  Q["Quader and the formats (quader., npm., …)"] --> F
  F --> R["Everyone who reads the file"]
```

## On the screens

Open **Details** of a file or a folder, or the tab **Details** of a package version, which shows the properties of its main file. Keys
that describe one file alone stand on that file only: a Terraform provider zip's `terraform.os`, `terraform.arch` and `terraform.h1`, and
the `terraform.subdirectory` of a module a remote fetched from GitHub.
The keys Quader and the format write stand under **Set by Quader**. **Edit properties** opens the editor: change a value, add a key, or take
a key of the repository's property sets with one click. **Also apply to everything below** in a folder's editor says how many files and
folders the change reaches before you save. Through a virtual repository you
see the member's properties, named, and change them in that member. The files of the system repositories `clamav`, `scanner-grype` and `scanner-trivy`,
which Quader writes for its own work, show none.

## In the API

| What | How |
|---|---|
| Read | `GET …/repositories/<repository>/properties?path=<path>`; `keys=a&keys=b` for some of them |
| Set, replace, remove | `PATCH …/properties?path=<path>` with a merge patch: `{"qa.status": "passed", "targets": ["linux", "darwin"], "old": null}` |
| A whole folder | add `recursive=true`: the folder and everything below it, in one step |
| Count it first | `GET …/properties/reach?path=<path>`: `items` that the change writes, `tooMany` when they are more than one change may |
| At upload | the header `Quader-Properties: ci.run="8812", targets=("linux" "darwin")` on any upload, or `/files/<project>/<repository>;build.number=17/<path>`; for Maven also in the deploy URL, `/api/maven/<project>/<repository>;build.number=17` |

## Find files by a property

| Where | How |
|---|---|
| The search's tab **Files** | **Filters** › **Property**: `qa.status=passed`; it finds files without a name or path |
| The API | `GET /api/v1/search/items?property=qa.status%3Dpassed`; repeat `property` (up to 10) for files that carry every pair |

The value must match whole; you see only files you may list, never those in the trash can.

## Who may

- Everyone who may read a file reads its properties, an anonymous reader of a public repository too. Never put a secret into one.
- Setting them needs the permission **annotate**, which the roles Developer, Maintainer and Owner hold. An upload with properties needs it
  besides **deploy**; without it the upload is refused and nothing is stored.

## Rules

- A key is up to 255 characters without `=`, `,`, `;`, `|`, an invisible character, a space that is not the plain one (a no-break space),
  or a space at its start or end; a value up to 2,400 characters.
- A value may hold an invisible character that changes the direction of the text, as dates and numbers in Arabic, Hebrew or Persian do.
  **Details** shows each as a small mark with its short name (**RLM**, **LRM**, …), so the value reads in the order of its characters;
  point at a mark to read what it is. Text copied from there holds the mark's name in place of the character; the editor's field and the
  API give the value as it is stored. The editor names them under the field and keeps them.
- Keys below `quader.` and below a format's own namespace (`npm.`, `nuget.`, `oci.`, `deb.`, `ansible.`, `clamav.`) are Quader's: you see
  them and cannot change them. Upper case makes no difference: `Npm.x` is refused too. An older key of that form can be removed, not
  changed.
- Through a virtual repository you read the properties of the member's file it serves; change them in that member.
- A package version's properties are those of its main file (the npm tarball, the NuGet package).
- One file holds up to 1,000 values, and one change reaches up to 100,000 files (the defaults; the administrator can raise both).

## Property sets

An administrator defines property sets in **Settings › Property sets** or through `/api/v1/property-sets`: the keys a team uses, each
free, one of a list, or several of a list, with a default. A repository's manager chooses its sets in the repository's settings, section
**Property sets** (`PUT …/repositories/<repository>/property-sets`, the choice from `GET …/property-sets/available`). A set
checks nothing on its own: the editor offers its keys, in its form, with the default in the field.

The API is in the reference ([properties](../reference/api.md#properties)), the codes in [Error codes](../reference/error-codes.md).
