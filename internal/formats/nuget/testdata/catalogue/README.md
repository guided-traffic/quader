# The NuGet catalogue's recorded answers (kit check 22)

Answers nuget.org gave on 2026-11-24, kept as they came, for the fixture of kit check 22
([catalogue_fixture_test.go](../../catalogue_fixture_test.go), remote-curation.md R-CUR-007, formats/nuget.md R-NUGET-035):

| File | Request |
|---|---|
| `service-index.json` | `GET https://api.nuget.org/v3/index.json` |
| `search-owner-jamesnk-1.json`, `search-owner-jamesnk-2.json` | the search resource with `q=owner:jamesnk&prerelease=true&semVerLevel=2.0.0&take=2` and `skip=0`, `skip=2` (totalHits 4) |
| `newtonsoft.json.bson-versions.json` | `GET https://api.nuget.org/v3-flatcontainer/newtonsoft.json.bson/index.json` |
| `newtonsoft.json.bson-registration.json` | `GET https://api.nuget.org/v3/registration5-gz-semver2/newtonsoft.json.bson/index.json`, decompressed |

## The README of a package not stored (R-CUR-028)

Answers of 2026-11-26, the address the service index's `ReadmeUriTemplate/6.13.0` names:

| File | Request | Answer |
|---|---|---|
| `newtonsoft.json-13.0.4-readme.md` | `GET https://api.nuget.org/v3-flatcontainer/newtonsoft.json/13.0.4/readme` | 200, `binary/octet-stream`, the Markdown as it came; the fixture serves it at the address of Bson 1.0.3 |
| (not kept) | `GET https://api.nuget.org/v3-flatcontainer/newtonsoft.json.bson/1.0.3/readme` | 404 `BlobNotFound` (XML): a version without a README |

## A v2 upstream: the PowerShell Gallery (Q-NUGET-252, Q-NUGET-253)

Answers of 2026-12-19, each cut to the entries named, for the fixture's third case:

| File | Request | Kept |
|---|---|---|
| `platyps-feed.xml` | `GET https://www.powershellgallery.com/api/v2/FindPackagesById()?id='platyps'&semVerLevel=2.0.0` | the first 3 of 31 entries (0.1.0.200, 0.10.0, 0.10.1); the gallery named no next link |
| `platyps-search-0.xml` | `GET https://www.powershellgallery.com/api/v2/Search()?$filter=IsAbsoluteLatestVersion&searchTerm='platyps'&includePrerelease=true&semVerLevel=2.0.0&$inlinecount=allpages&$top=4` | as it came: 4 entries, `m:count` 7 |
| `platyps-search-4.xml` | the same with `$skip=4` | as it came: 3 entries |

The searches were captured without `targetFramework=''`, which the catalogue sends since Chocolatey needs it; the gallery answers the same
four IDs and count with it (checked once on 2026-12-19). The fixture serves them at the address with it.

## A Chocolatey package's description (Q-NUGET-254)

Answer of 2026-12-19, kept as it came (CRLF inside its description), for the unit tests of
[catalogue_v2_held_test.go](../../catalogue_v2_held_test.go):

| File | Request | Answer |
|---|---|---|
| `git-2.56.1.2-entry.xml` | `GET https://community.chocolatey.org/api/v2/Packages(Id='git',Version='2.56.1.2')` | 200, one Atom `entry` of 6,858 bytes: a Markdown description, no `d:Summary`, the five addresses of Chocolatey's `.nuspec` |
