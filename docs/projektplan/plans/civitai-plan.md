# Civitai · models from civitai.com and civitai.red through a remote repository

> **State (2026-12-25):** planned, nothing built, no spec page yet. The owner's order of 2026-12-25: "Bitte den Support von
> AI-Modellen von civitai.com und civitai.red einplanen". It is built after the current fix run, the packages of
> [gaps-plan.md](gaps-plan.md) included; his word of the same day keeps the next week for the fixes. Recommended: **one new
> format `civitai` with the class remote and two upstream presets**, civitai.com and civitai.red. Eight packages CIV-1 to CIV-8,
> about 18 hours of building [I] and at most eight landing chains; CIV-9 (the class virtual) is not built, by the owner's answer
> of 2026-12-25. CIV-1 is a proof that lands no user-visible change and can overturn the shape. No change of the format contract
> and no migration is expected; CIV-1 and CIV-3 say so or stop. All three questions are answered
> ([below](#questions-for-the-owner)). A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-25; the code was read at `481e36f9a`, a few places again at `432039f96`. Every
statement about the two sites carries its source, all read on 2026-12-25:

| Mark | Means |
|---|---|
| **[V]** | read in this repository |
| **[V-doc]** | read in the site's public developer documentation, `https://developer.civitai.com/site/` |
| **[V-live]** | one unauthenticated `GET` of a small JSON document of the public API, from one place, with a generic client name |
| **[V-src]** | read in the site's public source, `github.com/civitai/civitai` at tree `5991a4e0`; nothing shows that this is what runs |
| **[V-tool]** | read in the source or the README of the tool named; the tool was not run |
| **[2nd]** | a search engine's excerpt of a page that refused an automated read |
| **[I]** | computed or inferred; every estimate |
| **[NV]** | not verified |

No account and no token was used, and no model file was downloaded. So nothing below about a download's answer is [V-live].

## A model in one flow

```mermaid
flowchart TB
  P["a person pastes a model's page address, its AIR<br/>or searches a word on the tab Upstream"] --> L["lookup: api/v1/models/&lt;id&gt; of the remote's site"]
  L --> V["the model by its title, its versions by their names<br/>kind, size, licence, content level"]
  V --> D["Download (R-CUR-010)"] --> Q["a row of the tab Downloads"]
  Q --> B{"content level, file choice,<br/>delivery rules"}
  B -- "held back" --> R["refused by Quader, nothing requested, the sentence says which bound"]
  B -- "allowed" --> F["GET &lt;site&gt;/api/download/models/&lt;version&gt;?fileId=&lt;file&gt;<br/>with the remote's token"]
  F -- "redirect, signed address" --> S["object storage: no token, egress rules"]
  F -- "401, 403, 410, 429" --> W["the row says whose it was and what helps (R-UI-299)"]
  S --> H{"SHA-256 as the site's document says?"}
  H -- "no" --> I["refused, nothing stored"]
  H -- "yes" --> C["stored; model check and ClamAV (R-MAL-044)"]
  C --> U["plain download address: browser, curl, wget, every tool that takes an address"]
```

## The two sites, as read

### What civitai.red is

- **One service under two hosts.** The site's source is one codebase that serves civitai.com as the "green" and civitai.red as
  the "red" host [V-src: `docs/multi-host-domain-aliases.md`]. Its terms of 2026-12-14 name civitai.red [V-src:
  `src/static-content/tos.md`].
- **The same API and the same catalogue** [V-live, five documents asked on each host]:

  | Asked on both hosts | Result |
  |---|---|
  | `api/v1/model-versions/mini/2514310` | the same bytes; its download addresses name civitai.com on both |
  | `api/v1/model-versions/2514310` | the same but for the host in `downloadUrl`, each host its own |
  | `api/v1/models/827184` (134,621 bytes, 17 versions, `nsfw: true`) | answered by both, the same size |
  | `api/v1/models?query=…` | the same items |
  | the same with `nsfw=true` | the same items, a mature model first, **on civitai.com too** |

- **So the host is no content filter.** Through the API civitai.com serves mature models as well. The split is one of the web
  pages: the operator's announcement calls .com the front door for PG and PG-13 and .red the one with everything, with one
  account for both, and says the API stays on civitai.com and is also reachable through civitai.red [2nd:
  `https://civitai.com/articles/28369`, which answered 403 to the read; its date is given as April 2026].
- **Two differences remain** [V-src]: some models have another name, description and file name on .com (a "SFW face"), and files
  of the kind Training Data are offered on .red only.
- **Not settled [NV]:** that one token works on both hosts (the shared code and the announcement say so, no token was tried);
  what other regions see (the source blocks some with 451 and gives others only the safe part). The plan does not depend on
  either: each remote has its own address and its own token.

### The API Quader needs

| Topic | Fact | Source |
|---|---|---|
| Search | `GET /api/v1/models` with `query`, `types`, `baseModels`, `tag`, `nsfw`, `limit` up to 100; with `query` only a cursor pages | [V-doc] `reference/models` |
| A model | `GET /api/v1/models/{id}`: every version with its files | [V-doc, V-live] |
| A version | `GET /api/v1/model-versions/{id}`; a short form at `…/mini/{id}` with `requireAuth`, `checkPermission`, `earlyAccessEndsAt` | [V-doc, V-live] `reference/model-versions` |
| By hash | `GET /api/v1/model-versions/by-hash/{hash}`: AutoV1, AutoV2, AutoV3, SHA-256, BLAKE3, CRC32 | [V-doc] |
| Download | `GET /api/download/models/{versionId}`, one file with `?fileId=` | [V-doc, V-live: the address in the document] |
| Its answer | a redirect to a short-lived signed address on another host | 302 [V-src]; the source of the operator's own CLI writes 307 [V-tool]; the documentation read says nothing of it |
| The storage hosts | not documented; the source names three kinds of store and no fixed host | [V-src]; **the hosts are not known** |
| Token | `Authorization: Bearer`, or `?token=`; one token of the account for every endpoint; "most model files need a token", some public files none | [V-doc] `guide/authentication`, `guide/cli` |
| Who am I | `GET /api/v1/me`, 401 without a token | [V-doc] |
| Limits | 429 with `Retry-After`; "There is no per-endpoint rate limit exposed as a stable contract" | [V-doc] `guide/errors` |
| Daily limit | downloads are counted per account and day, 429 above it | [V-src]; **the number is not known** |
| Refusals of a download | 401 needs a sign-in or the creator disabled it; 403 early access with a date, no access, or the site's own scan failed; 404; 410 archived. The reason is in the JSON body | [V-src] |
| A browser's name | the handler answers a browser with pages and redirects to the sign-in instead of JSON | [V-src] |

**Names.** A model, a version and a file each have a number. The site's URN is the AIR:
`urn:air:{ecosystem}:{type}:{source}:{id}[@{version}][+{fileId}][.{format}]`, for example
`urn:air:sdxl:checkpoint:civitai:827184@2514310+2402203` [V-doc: `guide/air`]. The numbers stay. **The names do not:** the
documentation shows the file of version 2514310 as `waiIllustriousSDXL_v160.safetensors` with the content level 31; live it is
`WAI-Nsfw-Illustrious-16.safetensors` with 60 [V-doc, V-live]. So a stored path is built from numbers.

**Files.** A version has one or more files, one of them `primary`. Each has a kind (17 in the site's enum: Model, Pruned Model,
VAE, Config, Archive, Training Data, Workflow and others), a format (SafeTensor and pickled forms among them), a size, the
site's own scan results and its hashes [V-doc, V-live]. `sizeKB` times 1,024 was the exact number of bytes in the one file
computed: 6,938,040,682 [I from V-live]. A model has one of 23 types (Checkpoint, LORA, TextualInversion, VAE, Controlnet,
Upscaler, Workflows and others) [V-live: `api/v1/enums`]. Preview images lie on `image.civitai.com`, 3.5 MB each in the example,
with their prompts in the document [V-live].

**What changes or goes.** Names, descriptions, levels and permissions change. A model can be `Archived` or `TakenDown`, and then
has no files [V-doc]. A version can be in early access or paid; that ends or stays [V-doc]. Quant files expire and training data
goes after 30 days [V-src].

**Content level.** `nsfwLevel` is a set of bits: PG 1, PG-13 2, R 4, X 8, XXX 16, Blocked 32 [V-src]. A model, a version and
each image have one. It rates what is shown with the model, not the weights [I]. It cannot be recomputed: version 2514310 has 60
while the 13 images of its document have only 1 and 2 [V-live]. The bit "Blocked" does occur in public answers (60 = 4 + 8 + 16
+ 32).

**Permissions.** Four fields, no SPDX name: `allowNoCredit`, `allowCommercialUse`, `allowDerivatives`, `allowDifferentLicense`
[V-doc]. `allowCommercialUse` is one string `{Image,RentCivit}` in the documentation and a list `["Image", "RentCivit"]` live,
and the reader takes both [V-doc, V-live]. The two flags `minor` and `poi` exist; the documentation does not define them [NV].

### What the terms say

Read in the site's public source, `src/static-content/tos.md` and `tos.green.md` (for civitai.com), both with the same words
here [V-src]; the rendered pages were not read. The spec will state no legal conclusion.

| Section | Words | What it touches |
|---|---|---|
| 11.4 | not allowed: use of the service through "any engine, software, tool, agent, device, or mechanism …, except (a) through interfaces we expressly provide for automated access, such as our public API …, in each case accessed with your own valid credentials and within any applicable rate limits" | Quader asks the public API alone and reads no web page; "your own valid credentials" speaks for a token on every remote |
| 6.1 | the licence is "solely for your personal, non-commercial use", "non-transferable" | a company's or a team's use of one account |
| 9.2, 9.4 | a creator's content is licensed to each user "through the Service, unless another license is specified"; models carry their own terms | keeping a copy and giving it to the readers of a repository |
| 2 | users are 18 or older | who may read a repository of civitai.red |

What is the owner's or an installation's operator's to judge: whether a team may use one account, whether copies may be shared,
whether use at work is "personal, non-commercial". Quader's part is to say so where the remote is created (question 1).

## Settled first: who fetches, and can it be pointed at Quader?

| Tool | Address of the site changeable? | What it asks, and its token | Through Quader |
|---|---|---|---|
| Browser, curl, wget | the address is typed | the file; `Authorization: Bearer` or Basic of Quader's token | **yes**, the plain download address |
| The operator's CLI `civitai` (v0.1.167, Go; also on npm) | **yes**: `CIVITAI_BASE_URL` or `base_url`; a path below the host works | `api/v1/models`, `models/{id}`, `model-versions/{id}`, `by-hash`, then the document's `downloadUrl`; Bearer from `CIVITAI_TOKEN`; checks the SHA-256 | **yes, where Quader's address is public and https.** Its `download` refuses a host that resolves to a private address [V-tool]; such an installation can be browsed with it, not downloaded from |
| InvokeAI | no; installs from any address | the file; a token per address pattern (`remote_api_tokens`), sent as Bearer | **yes, by the plain address**; a private address needs `allow_private_download_urls: true` |
| ComfyUI-Manager | no; takes any plain address | the file; no token for other hosts | only from a repository of the level public |
| comfy-cli | no for lookups; takes a plain address | the file; a token for other hosts [NV] | the plain address, a public repository for certain |
| ComfyUI-Lora-Manager, Stability Matrix, Civitai Helper of the web UI | **no**: the host is fixed in the code | the site's API | **no.** The file is downloaded from Quader and put into the tool's model folder |
| civitai-hub 0.3.2 | no: only the two sites are trusted, says its README | the site's API | no |
| civitdl 2.2.0 | [NV] | | |

**In plain words:** a pull-through proxy as npm's or Hugging Face's works for one client, the operator's own CLI. Everybody else
gets a model in two steps: fetch it into the repository on Quader's page (or by Quader's API), then use its plain download
address. Quader has both steps already: the tab Upstream with search and lookup, `POST …/downloads` and the tab Downloads
(R-CUR-007, R-CUR-010, R-CUR-011) [V]. This decides the shape: the page is the main way, the site's API below the repository is
the smaller part.

## The shape, weighed against this code

| Option | For | Against | Cost [I] |
|---|---|---|---|
| **(a) a format `civitai`, class remote, both sites as presets** (recommended) | names, versions, kinds, sizes, permissions and SHA-256 come from the site's document; search, lookup, downloads ahead, delivery rules, model check, connection test and failure details are the platform's already; the CLI works | a format to keep, for one provider | 8 packages, 18 h |
| (b1) a generic remote on `https://civitai.com/` | nothing to build | cannot work: a generic remote sends no query upstream ([Q-GENERIC-21](../../spec/formats/generic.md#q-generic-21--the-upstream-url-is-a-folder-and-no-query-goes-upstream)), so `?fileId=` is lost; the file is stored under a number, has no name, version or permission; nothing checks its hash; no content level | 0 h, no use |
| (b2) the format `huggingface` stretched | its model pages and its check of a commit's files | another protocol in every request: `org/name`, git commits, a tree, `resolve` with its own headers. Only the storage is alike, and that is the platform's. Two protocols in one format would leave every rule of it with two cases | about as (a), and worse to keep |
| (c) two formats, one per site | the site shows in the repository's type | the same API, numbers and files: two copies of everything; a model fetched from both would be two packages of two formats | nearly twice (a) |

**One preset or two.** civitai.com alone would do for the API as observed. Two are recommended: the owner named both sites; the
content level starts at another value on each (question 2); the names of some models and the training data differ; and the
operator may let the hosts drift further apart. A second preset is a row, not code. The site's numbers are the same on both, so
a page address of either site can be pasted into a remote of the other, and one file fetched from both is stored once, by its
digest [V: the blob store].

**The classes.** Remote only.
- *Local*: nothing publishes to it. No client uploads a model to an address of the user's choice; the CLI's upload goes through
  the site's own flow [NV in detail]. A team's own models have a home already: a local Hugging Face repository or a generic one.
- *Virtual*: with one kind of member it joins two remotes of one catalogue. It pays off only for one address with two tokens
  (question 3).

### The standard flow

1. **New Civitai repository**: pick **Civitai** or **Civitai (civitai.red)**, a key, the visibility. The provider's terms are
   confirmed, as for Anaconda's. The token field says that most files need one and that every reader uses what its account may
   fetch.
2. **Test connection**: address, DNS, TCP, TLS, then the site's three: **Catalogue** (`api/v1/models?limit=1` reads as the
   API's), **Account** (`api/v1/me` with the token; skipped without one, and says what then fails), **A model** (one model of
   the first answer read with its versions, the real call every fetch starts from). It downloads no file: that would count
   against the account's day.
3. **Upstream**: paste a model's page address, an AIR or a number, or search a word.
4. The model with its title, its versions by name ("v16.0"), base model, type, kind and size of the file, permissions, content
   level. **Download** takes the version's primary file.
5. **Downloads** shows the progress; the version's page then has the address to copy and the commands.

**On demand:** the content level bound, which files of a version, "only safetensors", the trigger words, the site's numbers and
the AIR, SHA-256 and the other hashes in **Details** (R-UI-283), the delivery rules.

## The platform, today and what Civitai needs

| Topic | Today [V] | What Civitai needs | The smallest change | Package |
|---|---|---|---|---|
| Presets | `UpstreamPreset` with `Settings`, `Terms`, `ProbePath` ([catalog.go](../../../internal/formats/catalog/catalog.go)); notes for Anaconda, Chocolatey, Ollama | two presets, one note | the presets' rows; the constant `civitai` in `termsNotes`, its words in [upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts) | CIV-3 |
| Package and version | a normalized name and a display name ([hooks.go](../../../internal/formats/hooks.go)); an Ansible role is `role/<id>` and shows `<owner>.<name>` | the package is the model's number, shown by its title; the version is the version's number, shown by its name | `SetDisplayName` for the title, as Ansible does | CIV-3 |
| A version's name on screens | `DisplayVersion` is a column; no version list or screen reads it; a commit and an image's tag have rules of their own ([commit-name.ts](../../../web/src/app/views/packages/commit-name.ts)) | "v16.0", never `2514310` | the API's version rows carry the display version where it differs; one place in the web reads it | CIV-4 |
| A search hit's name | `discover.Hit` has `Name` and no display name; `PackageInfo` has one ([catalogue.go](../../../internal/mirror/discover/catalogue.go)) | the title | `Hit.DisplayName` and `VersionFacts.DisplayVersion`, the API's members, the tab Upstream | CIV-4 |
| Redirects | up to 5 hops, https only, each checked by the egress rules, the credential only to the upstream's origin ([R-REPO-039](../../spec/repositories-and-proxy.md#r-repo-039--upstream-redirects)) | exactly that | none | CIV-1 proves |
| Large files | a fill above one part is staged in the object store ([R-STOR-118](../../spec/storage.md#r-stor-118--a-fill-larger-than-one-part-is-staged-in-the-object-store-not-in-the-spool)); Hugging Face and Ollama take 150 GiB per file | the same | the same bound | CIV-3 |
| Why a fetch was refused | `RefusalReader` sees status and headers, not the body ([remote.go](../../../internal/formats/remote.go)); the attempt's details show the body's head (R-UI-299) | "early access until 3 January" | the sentence comes from the version's document, read before the fill (`requireAuth`, `earlyAccessEndsAt`, `mode`); the body stays a detail. If CIV-6 finds no place to put it, it says so before it touches the contract | CIV-6 |
| A setting that holds versions back | `minimumReleaseAge` of `vsx`, before a fill and in every list ([R-VSX-022](../../spec/formats/vsx.md#r-vsx-022--a-minimum-release-age)) | the content level | the same place, plus the serve point | CIV-2, CIV-3 |
| Delivery rules | match names and versions | allow or block single models by number | none; level and file kind cannot be such rules, they are settings | none |
| Model check | by content, whatever the format ([R-MAL-044](../../spec/malware-scanning.md#r-mal-044--the-model-check-a-pickles-imports-the-headers-of-safetensors-and-gguf)) | the same | none | none |
| Failure rows, bandwidth, quotas, storage cleanup, audit | for every remote | the same | `DownloadUnitVersion` and the declarations the kit asks for | CIV-3 |

**Paths and documents.**
- A file is stored at `models/{modelId}/{versionId}/{fileId}/{file name}`. The last part is for people and tools; the numbers
  decide.
- The file's address upstream is built from the remote's own origin and the numbers. The host in the site's `downloadUrl` is
  never used. A file can belong to another version than the one that lists it (a linked VAE) [V-src], so the version in that
  address is read, checked to be a number, and taken.
- The model's document is kept 600 seconds, as a Hugging Face commit's is, bounded at 8 MiB; the one read had 134,621 bytes.
- To the CLI Quader answers the same document with its own addresses, without the images (the documentation allows an empty
  list) and without what a bound holds back.
- No package signature exists for these files (`formats.NoSignatures`); no advisory source knows them.

## Security and policy, case by case

**Serialized models that run code.** Loading a pickled checkpoint can run code; safetensors cannot do that by its form.

| File | Today [V] | For this format |
|---|---|---|
| safetensors, GGUF | the header is checked | nothing new |
| PyTorch checkpoint, pickle | the imports are walked; a dangerous one makes the file `infected`, and it is not served | nothing new |
| above ClamAV's limits (most checkpoints) | clean by its structure alone ([H-3060](../../security/malware-scanning.md#h-3060--a-model-file-above-clamavs-limits-is-clean-by-its-structure-alone)) | said on the guide's page |
| Archive, workflow | ClamAV, and since GAP-27 the model check for the files of a zip or a compressed tar; what it does not read is listed ([H-3062](../../security/malware-scanning.md#h-3062--forms-of-a-model-file-the-model-check-does-not-read-are-judged-by-clamav-alone)) | the default takes the primary file only; the guide says it |
| anything new, gate not strict | served until its verdict ([H-1110](../../security/malware-scanning.md#h-1110--with-the-switch-off-new-content-is-served-before-it-is-scanned)) | the installation's switch, not a new one |

The site's own scan (`pickleScanResult`, `virusScanResult`) is shown as the site's word and never counts as Quader's verdict. A
setting **Only safetensors files** refuses every other weight format before the fetch; it is off by default, as Hugging Face has
no such bound and the model check judges a pickle. **What stays the user's risk:** an import no list names (H-3086), a workflow
or an extension a tool runs because the model's description says so, and what the model produces.

**Content level.** A setting of the remote, **Highest content level**: PG, PG-13, R, X, XXX or No bound.
- *Where:* before the fetch, by the version's document; in the search, the lookup and the CLI's lists; and at the serve point.
- *How:* a level passes when it has no bit above the bound. A missing level, 0 or an unknown bit is refused by every bound.
  "Blocked" counts as above XXX, so it passes "No bound" alone.
- *At the serve point* the level **stored with the version when it was fetched** is compared, never the site's word of today. If
  the administrator lowers the bound, stored files above it are no longer served: that is Quader's own rule. If the site rates a
  model anew, nothing stored changes: a remote's restrictions end where the data is stored.
- *What a refused fetch says:* "This model is rated X on Civitai; this repository takes models up to PG-13. A maintainer of the
  repository can change the bound." The side is Quader, and it is not retried.
- *Its limit, said beside the field:* it is the site's rating of what is shown with the model. It says nothing of what the model
  can make.
- A model flagged `minor` with a level above PG-13 is refused under every bound, "No bound" included. CIV-2 first settles from
  the source what the flag means; until then this is a cautious reading [NV].
- *Pictures:* Quader shows and stores no preview image. Each has a level of its own, they are megabytes each, and a reader's
  browser would otherwise ask a third host.
- An installation-wide bound over every remote is left out. Who may create remotes and set this field is decided by the
  permissions that exist.

**The token.** One account per remote
([Q-HF-15](../../spec/formats/huggingface.md#q-hf-15--a-gated-model-is-read-with-the-remotes-one-hub-account)), stored
encrypted, never shown, never in a log, sent as `Authorization` to the remote's own host only, never as `?token=`. The storage
host gets none. A reader's Quader token never goes upstream.

**Early access and paid versions.** Fetched when the remote's account may, refused with the site's reason and date when not.
Once stored, Quader's members and visibility decide alone, by the owner's rule. That the account's licence is personal is what
the terms' note says.

**Egress.**
- Default address policy: works, the storage hosts are public.
- An installation that allows only listed hosts at its proxy or firewall: the two sites can be listed, the storage hosts cannot,
  since they are not documented and may change. A refused download names the host in its details (R-UI-299). The guide says so.
- Offline: what is stored stays readable by its plain address; search and lookup say that the remote is offline.
- The edge in front of the site can answer a page for browsers instead of JSON. A tool's source reports it for civitai.red's web
  pages [V-tool]; the API answered. Quader reads that as a failure of its own name, "the site answered a page for browsers", and
  never tries to pass it.

**Bounds.** 150 GiB per file; 8 MiB per document; 1,000 versions per model and 200 files per version read, more refused with the
count; a "whole model" download uses the bulk's bounds that exist (100 GiB by default, which 17 checkpoints of 6.5 GiB exceed)
[V, I]. 429 with `Retry-After` pauses the remote as for every format.

**The hash.** The bytes must have the SHA-256 and the size of the site's document. A file without a SHA-256 (not scanned yet) is
refused with that sentence, and a later attempt may pass.

## Packages

S is about 1 hour of building, M 2, L 3 [I]; each lands with a chain of its own or in a bundle.

| ID | Content | Files | Size | Screen | Migration | Depends on | Leaves out |
|---|---|---|---|---|---|---|---|
| CIV-1 | **The proof.** A test upstream with three hosts (two sites, one store) that answers documents written from the public documentation; the reader of a model, a version and a file; a test-only format in the integration area, as [probeformat_test.go](../../../test/integration/files/probeformat_test.go) has one, that fetches one file of 1 KiB end to end from each site. **It decides:** both sites by one reader; the redirect without the token; the hash against the document; the refusals of a download; no contract change, no migration. If one fails, the plan is written anew before CIV-3 | `test/civitaistub/`, `internal/formats/civitai/api/`, `test/integration/civitairemote/` | M | no | no | none | the registered format |
| CIV-2 | **The rules as a leaf.** Page address of either site, AIR, download address and number read into numbers; the content level's comparison; the choice of files; the permission fields into words; the sentence of each refusal; what `minor` and `poi` mean, from the source | `internal/formats/civitai/rules/` | M | no | no | none | where they are applied |
| CIV-3 | **The remote.** The spec page with its decisions; the format registered with both presets and the terms' note; paths, documents, fill, hash; the settings and their defaults, the bound before the fetch and at the serve point; the lookup by number; versions the site dropped stay; the conformance kit; the manual's page and every list of formats | `internal/formats/civitai/`, `internal/formats/all/`, `api/openapi.yaml`, [formats.md](../../developer/formats.md#how-to-add-a-format)'s steps, `docs/spec/formats/civitai.md`, `docs/manual/formats/`, `docs/security/` | L | the generated settings, the note | not expected: level and hashes in the version's attributes | CIV-1, CIV-2 | search, the CLI, the model's page |
| CIV-4 | **Names instead of numbers.** `Hit.DisplayName`, `VersionFacts.DisplayVersion`, the version rows' display version in the API and at every place that names a version. For every format; only Civitai fills them now | `internal/mirror/discover/`, `internal/packages/view/`, `internal/api/v1/`, `api/openapi.yaml`, `web/src/app/views/packages/`, `web/src/app/features/repositories/upstream/` | M | yes | no | none | other formats' titles |
| CIV-5 | **Search and paste.** The site's search with its cursor, the bound applied; the pasted forms of CIV-2; type, base model, size and permissions of a hit; the preview of a whole model's download | `internal/formats/civitai/catalogue*.go`, the tab Upstream's words | M | yes | no | CIV-3, CIV-4 | browsing by creator or tag |
| CIV-6 | **Test and failures.** The three stages of the connection test; the page for browsers as a failure of its own; early access, sign-in needed, disabled, archived, the day's limit, each with its sentence, its side and whether another attempt helps | `internal/formats/civitai/probe*.go`, `refusal.go`, `connection-test-words.ts` | M | yes | no | CIV-3 | |
| CIV-7 | **The operator's CLI.** `api/v1/models`, `models/{id}`, `model-versions/{id}`, `by-hash/{hash}` and `api/download/models/{id}` below the repository, with Quader's addresses; the CLI's requests replayed in order | `internal/formats/civitai/routes*.go`, `test/integration/civitairemote/` | M | no | no | CIV-3 | the short form, the hash lists, uploads |
| CIV-8 | **The page and the setup.** The model's and the version's page (title, versions by name, type, base model, trigger words, permissions, level, files; numbers and hashes in Details); the setup for browser, curl, wget, the CLI and InvokeAI, with the private-address case of both; the guide; the seed; renders in both schemes, wide and narrow | `internal/formats/civitai/{view,setup}.go`, `guide/`, `web/src/app/views/packages/`, `web/e2e/` | L | yes | no | CIV-4, CIV-5 | preview images |
| CIV-9 | **Not built, by the owner's answer of 2026-12-25** (a virtual can follow later): the class virtual over remotes of the format, by the platform's claims and member order | `internal/formats/civitai/virtual.go`, `test/integration/civitaivirtual/` | M | the setup | no | CIV-3, CIV-7, question 3 | |

**Whole cost [I]:** six M and two L are 18 hours of building, a little over two working days, plus eight landing chains (fewer
when bundled); CIV-9, which is not built, would add 2 hours. In the builder-days the other plans count with, about 14.

| Builder | Packages, in hours of building |
|---|---|
| 1 | CIV-1 (0 to 2), CIV-3 (2 to 5), CIV-5 (5 to 7), CIV-8 (7 to 10) |
| 2 | CIV-2 (0 to 2), CIV-7 (5 to 7) |
| 3 | CIV-4 (0 to 2), CIV-6 (5 to 7) |

The longest chain is CIV-1 → CIV-3 → CIV-5 → CIV-8, about 10 hours without the landings. After CIV-3 a model can be fetched by
its number; after CIV-5 by its page's address. The bound lands with the first package a user can create the format with, never
after it.

**Shared files to schedule:** `api/openapi.yaml` and the German texts (CIV-3, CIV-4, CIV-6, CIV-8), `format.go` (CIV-3, then
CIV-7), the declaration tests in `internal/formats/all/` (CIV-3).

**What no package may assume.** No test asks a site. The test upstream's documents are written from the documentation, with
invented models of harmless names. A builder who needs a fact of the site that is marked [NV] here says so and does not guess.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier. Estimates [I]; the comparison is [test-cost.md
§17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) [V].

| Tier | What | Data | Seconds [I] | Mean format [V] |
|---|---|---|---:|---:|
| Unit | the reader, the forms of an address, the level's comparison, the choice of files, permissions, refusals, stages; a fuzz of the reader and of the AIR | documents of 1 to 4 KB | about 1.5 | 88 |
| Conformance kit | the registered format | bytes | under 0.5 | 0.5 |
| Integration, `civitairemote` | the fetch from both sites through the redirect, no token at the store, a wrong hash, the bound before the fetch and after storing, a refusal of each status, a download ahead, the CLI's order of requests | files of 1 KiB; "large" is a declared size | about 8 | 200 |
| End-to-end leg | **none** | | 0 | 18 min |
| Nightly | nothing | | 0 | 18 min |
| Renders | the tab Upstream, the model's page, the settings, the setup | the seed | about 8 pairs, 1.5 runner-minutes | 76 tests, 13 min |

**Why no real client.** Exactly one client can be pointed at Quader, the operator's CLI, and its download refuses a host on a
private address and anything but https [V-tool]. A service of the kind cluster has a private address, so a leg would need a
public address or a changed client; a changed client proves nothing. What it would show is the order of its requests and that it
reads the answers; the replay of CIV-7 holds that. One run by hand against an installation with a public address is a
measurement, written down once in CIV-7's decision when such an installation is at hand; until then the guide says "read in its
source, not run".

**With 25 formats.** Every push gains about 10 seconds over the shards, whatever the number of formats. No leg, no client image,
nothing in the nightly, nothing in another format's set. CIV-4 changes shared code and starts npm's leg once.

## Decided by the development agent, with the reason

| Decision | Why |
|---|---|
| A package is the model's number, shown by its title; a version is the version's number | a file name and a level of the documentation's example differ from the live ones [V-doc, V-live]; a number is what the site, the AIR and every tool use |
| Versions are ordered by number | in the model read, number and date have the same order [V-live] |
| A typed number means a model | versions have numbers of their own, and one number can be both a model and a version; a version is pasted as an address or an AIR |
| **Download** takes the primary file; **All files** is a detail and never takes training data | the primary file is what the site offers first; a version can hold several forms of many GB |
| Without a token the remote works, and says what will fail | some files need none [V-doc]; the field recommends one, as section 11.4 of the terms speaks of credentials |
| No web page of either site is ever read | the terms allow automated access through the API; the API answers all that is needed |
| No preview images | above, "Content level" |
| The bound applies to stored files by the level stored | the administrator's rule must hold; the site's later word must not reach past the store |
| A creator's permissions are shown and block nothing | they are terms between creator and user; Quader cannot see the use |
| Built after the current fix run, the packages of the gaps plan included | the owner on 2026-12-25: the next week is for the fixes; it stands until he says otherwise |

## Questions for the owner

Each blocks what it names; they were asked one at a time, in this order. **All three are answered;** their options stay as they
were put to him.

**1. The terms (blocks CIV-3).** Civitai's terms allow automated access through its API with "your own valid credentials", and
license the service for "personal, non-commercial use". May Quader offer the two sites as one-click choices?
- **(a) Yes, with the note and a confirmation when the remote is created (recommended).** As decided for Ollama's and Anaconda's
  terms: who runs the installation knows the use and decides. Quader keeps to the API. A new version of the terms asks again.
- (b) Yes, with a note and without a confirmation. One step less; nobody has to have read that the licence is personal.
- (c) No presets; an address can be typed. Then the format has no plain way in, and the terms are the same.

**His answer (2026-12-25): "Option A".** Both sites are one-click choices, with the note on the terms and the confirmation, and
a new version of the terms asks again.

**2. The content level a new remote starts with (blocks CIV-3's defaults).** The API of both sites serves mature models.
- **(a) PG-13 for civitai.com, No bound for civitai.red (recommended).** It is how the operator describes the two sites [2nd];
  who picks .red picks it for that. The value stands in the field. The price: on civitai.com many known models are refused until
  the bound is raised, since one mature sample is enough; of the three hits of the search read, two were above PG-13 [V-live].
  The refusal says so.
- (b) No bound on both. Nothing surprises; a team that chose .com for its safe catalogue gets everything.
- (c) PG-13 on both. The careful one; a .red remote would refuse most of what it is for until someone changes it.

**His answer (2026-12-25): "Option a".** PG-13 for civitai.com and no bound for civitai.red, a value in the field that can be
changed.

**3. The classes (blocks only CIV-9).** Remote alone, or more?
- **(a) Remote alone (recommended).** No client publishes to such a repository, and own models have a home in Hugging Face and
  generic.
- (b) Remote and virtual, 2 hours more: one address over both sites, or over two accounts.
- (c) All three. A local would need an upload of Quader's own, a page that writes the site's documents, and has no client: at
  least as much again as CIV-3 [I].

**His answer (2026-12-25): "a".** A remote alone, no local and no virtual. CIV-9 is not built; a virtual can follow later
without a rebuild.

## What could not be established

- The hosts a download is redirected to, and whether they are stable: no download was requested.
- The number of downloads an account has per day.
- Whether one token works on both hosts, and what each host answers from other regions.
- That the public source is what runs, and the full text of the operator's announcement.
- The meaning of `minor` and `poi`, and how a model's level is computed.
- How the CLI behaves against Quader: its source was read, it was not run. Whether civitdl can be pointed elsewhere.
