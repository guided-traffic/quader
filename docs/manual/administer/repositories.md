# Managing repositories

Create, edit or delete a repository, and order a virtual one's members.

## Where repositories are

**Your work › Repositories** lists every repository you see, filtered by project, format, class or
**Disabled only**. A project's **Repositories** shows its own and offers **New repository**.
The badge **System** marks the two repositories Quader keeps for its scanners ([Upstream registries](upstream-registries.md#where-the-system-repositories-show)).

Classes, keys and addresses: [Repositories](../use/repositories.md). A remote's upstream, cache and mirror:
[Remote repositories](remote-repositories.md).

## Create a repository

**Who:** the project's Owner, and in every project holders of `repositories:write-config` (admin, repository-admin)

1. In the project's **Repositories**, select **New repository**, choose **One repository** and the format's tile.
2. Choose the **Class**: **Local**, **Remote** or **Virtual**. A class the format lacks says why.
3. Keep or change the suggested **Key**, part of every address. Key, class and format never change.
4. A remote adds its **Upstream**, a virtual one its **Members** and **Deployment target**.
5. Select **Create repository**, or **Show as API request** for JSON and curl.

**Repository set** creates three: `<format>-local`, `-remote` and `-virtual` over both.

**Advanced settings** hold the rest. A key is unique in its project until a deleted
repository is gone; `batch-create`, `batch-update`, `batch-get`, `batch-delete` and `quick-setup`
are reserved.

## Settings every repository has

| Setting | Default | What it does |
|---|---|---|
| **Description** | empty | For every reader, at most 2,000 characters |
| **Icon** | the format's icon | A picture, set like [your avatar](../get-started/sign-in-and-find-your-way.md#your-avatar); lists show the format on its corner |
| **Administrator notes** | empty | Only the project's Owner and holders of `repositories:read-config`, at most 8,000 characters |
| **Include patterns**, **Exclude patterns** | empty: everything | What the repository admits; an exclude wins. Up to 100 each; **Pattern syntax** explains `*`, `**`, `?` and `\`. A virtual repository's lists and searches follow them too |
| **Hide existence from callers without access** | the installation's setting | `404` instead of `403` to a refused read |
| **Names** (local, not generic) | none | Claimed names and prefixes; only managers and those **Reserved for** names (hidden from plain readers) start new ones. First publishes claim up to 10,000 names (removable), fetched copies none; then a prefix protects |
| **Download links** | on | Off streams every download through Quader ([Download links](download-links.md#a-repositorys-opt-out)) |
| **Disable repository**, in **Advanced** | off | Serves and accepts nothing, keeps its content; virtual repositories skip it |

A pattern matches generic files' paths and package or image names elsewhere (`@acme/*`, `team/*`). A remote has none: its
[delivery rules](remote-repositories.md#delivery-of-a-remote-repository) decide. A virtual repository's
pattern, a claim or a pin rule for `nginx` or `library/nginx` covers both only on Docker Hub members.

### Visibility

**Visibility level** (**Private**, **Internal**, **Public**) says who reads the packages besides the project's members and those a
policy names ([Permissions](permissions.md)). A new repository starts at the lower of the installation's default and the project's
level; a level above the project's is disabled. An Owner may keep, not newly choose, a level restricted to administrators.

**Wiki visibility** gives a README or documentation a lower level; it opens by itself when the two differ.

### Format settings

Under **Advanced settings**: [npm](../formats/npm.md#settings), [NuGet](../formats/nuget.md#settings), [OCI](../formats/container-images.md#settings),
[Debian](../formats/apt-packages.md#settings), [Ansible](../formats/ansible-collections.md#settings),
[Alpine](../formats/apk-packages.md#the-repositorys-settings), [Generic](../formats/files.md#settings), [Go](../formats/go-modules.md),
[Maven](../formats/maven.md), [RPM](../formats/rpm.md), [Composer](../formats/composer.md), [Hugging Face](../formats/hugging-face.md).

## Members of a virtual repository

![The members of a virtual npm repository: the repositories available, the members in their resolution order and the deployment target](../shots/virtual-members.light.webp)

A virtual repository asks its members, repositories of its project and format, in order; the first answer wins. A virtual
member's members stand in its place, under its rules.
**Deployment target** names the local member that takes a publish; **None** makes it read-only. **Explain a path** shows each member's answer, the rule or claim that keeps the path from it, and the document it reads.

A member may also be a switched-on registry of the project Upstream, written `upstream/<key>`.
One switched off later stays as a placeholder, skipped:

| Badge | What to do |
|---|---|
| **Not switched on**, **Switched off** | Ask an administrator; the repository needs no change |
| **No longer offered** | Remove the member |

A name only the placeholder would serve gets `404` with that reason. The registry's level
decides who reads ([Upstream registries](upstream-registries.md#who-reads-a-registry)).

## Protection against dependency confusion

A public package could replace an internal namesake.

| Defence | What it does |
|---|---|
| Namespace claim of a local repository | A claimed name resolves only from the claimant: in virtual repositories containing it, or format-wide and refused at its remotes, whose stored copies only their managers see, with the reason |
| Shadowing check | A first publish of a name a remote member serves needs a claim or `manage` (`403 shadows_remote_package`), also of one held as fetched copies. Any change that shadows (claim removal, delete, priority switch, Debian suite, RPM path) lists names first, audited, also those [not checked](../operate/limitations.md#remote-repositories-and-bastions). With names you neither read nor administer, their Owner or an administrator makes it (`403 shadowing_withheld`) |
| Pin rule of a virtual repository | Names come only from listed members |

A virtual repository with local and remote members, no pin rule or claim, and the first-publish claim off warns
`dependency_confusion_unprotected`.

Audits through the claimant or its virtual repositories omit the name's public advisories; the claimant and
local members beside it hide its findings, except on copies from a remote.

## Settings that are set through the API

Pin rules, package ownership and these members have no field: change the **Stored document** in
**API** with `PATCH` and `If-Match` ([Management API](../reference/api.md#repositories)).

| Member | What it sets |
|---|---|
| `local.packageOwnership` | `enforce` (default with package names): after the first publish only owners, `manage` holders and administrators change a name |
| `local.autoClaim` | Whether a name's first version claims it; on with package names |
| `priorityMember` | Local or remote member asked first in every virtual repository |
| `virtual.mergedMetadataTtlSeconds` | Lifetime of merged documents |
| `remote.connectTimeoutMs`, `readTimeoutMs` | Upstream request timeouts |
| `remote.cacheFillAction` | What filling the cache needs besides `read`: nothing, or `deploy`, which then fills it on every endpoint that fills caches and through a Bastion |
| `remote.cache.maxStaleSeconds`, `availability.failureThreshold`, `circuitOpenSeconds` | Expired metadata served while the upstream fails; when it counts as down |
| `remote.integrity`, `remote.limits`, `remote.sourceNetwork` | Checksum and content-type policy, size (but the largest file) and concurrency bounds, the source address |

## After a restore

A restore re-applies what narrowed a repository since the restore point: patterns, pin rules, claims, removed members and
upstream keys, stricter ownership, security, delivery and download-link settings.
A repository that could serve more, or whose upstream, upload or format settings were tightened, even if loosened again, is
disabled and listed `suspended` with the change. Set it again, replaced credentials included, and enable it
([Backup and restore](../operate/backup-and-restore.md)).

## Edit, disable or delete

**Changed by someone else since you
opened it** offers **Copy my changes**, **Reload (discard mine)** and **Overwrite**. A higher visibility level, a further Bastion, another
upstream address or host, and a looser malware, signature or vulnerability setting ask for a recent sign-in.

**Advanced** holds **Disable repository**, **Move to another project** ([Projects](projects.md)) and **Delete repository**.
A disabled remote keeps its cache: **Delete cache** empties it in a background job and needs `delete`
([Permissions](permissions.md#actions)); without the right to change the settings, **Advanced** shows it alone.
Deleting is final and asks for the key and a recent sign-in. A member or target of a virtual repository is refused; **Delete** in
the list's row menu offers **Also remove it from the virtual repositories that include it**. Its content goes in
a background job. Only an administrator deletes a repository that reserves names installation-wide.

## File operations

**Upload** on the repository's page: see [What works with which format](../reference/formats.md#repositories). Elsewhere the client
publishes; Terraform ([modules and providers](../formats/terraform.md#install-and-publish)) also takes a `PUT`. Only an administrator removes items outside the include patterns or in a disabled repository (`DELETE …/items`,
[Management API](../reference/api.md#items)).
