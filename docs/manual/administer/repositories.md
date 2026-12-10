# Managing repositories

Create a repository in its project, set what every repository shares, order a virtual repository's members, and edit or delete one.

## Where repositories are

**Your work › Repositories** lists the repositories of every project you can see, filtered by project, format, class or
**Disabled only**; the admin area has none of its own. A project's **Repositories** shows its own and offers **New repository**.
The badge **System** marks the two repositories Quader keeps for its scanners ([Upstream registries](upstream-registries.md#where-the-system-repositories-show)).

Classes, keys and addresses: [Repositories](../use/repositories.md). A remote's upstream, cache and mirror:
[Remote repositories](remote-repositories.md).

## Create a repository

**Who:** the project's Owner, and in every project holders of `repositories:write-config` (admin, repository-admin)

1. In the project's **Repositories**, select **New repository** and pick the format's tile; **Search by package type** narrows them.
2. Choose the **Class**: **Local**, **Remote** or **Virtual**. A class the format lacks is shown unavailable, with the reason.
3. Keep or change the suggested **Key**. It is part of every address and never changes, and neither do the class and the format.
4. A remote repository adds its **Upstream**, a virtual one its **Members** and **Deployment target**.
5. Select **Create repository**, or **Show as API request** for the same request as JSON and curl.

Everything else waits in the closed **Advanced settings**, each field showing its default. A key is unique in its project and stays
taken until a deleted repository is gone; `batch-create`, `batch-update`, `batch-get`, `batch-delete` and `quick-setup`
are reserved.

## Settings every repository has

| Setting | Default | What it does |
|---|---|---|
| **Description** | empty | Shown to every reader, at most 2,000 characters |
| **Administrator notes** | empty | Shown only to the project's Owner and holders of `repositories:read-config`, at most 8,000 characters |
| **Include patterns**, **Exclude patterns** | empty: everything | What a local or virtual repository admits; an exclude wins. Up to 100 each; **Pattern syntax** explains `*`, `**`, `?` and `\` |
| **Hide existence from callers without access** | the installation's setting | `404` instead of `403` to a refused read |
| **Names** (local, not generic) | none | Names and prefixes it claims; only those a prefix is **Reserved for**, or a manager, start names there |
| **Download links** | on | Off keeps every download streamed by Quader ([Download links](download-links.md#a-repositorys-opt-out)) |
| **Disable repository**, in **Advanced** | off | Serves and accepts nothing, keeps its content; virtual repositories skip it |

A pattern matches paths of generic files and package or image names elsewhere (`@acme/*`, `team/*`). A remote repository has none: its
[delivery rules](remote-repositories.md#delivery-of-a-remote-repository) decide.

### Visibility

**Visibility level** (**Private**, **Internal**, **Public**) says who reads the packages besides the project's members and those a
policy names ([Permissions](permissions.md)). A new repository starts at the lower of the installation's default and the project's
level; a level above the project's is disabled, and raising one asks for a recent sign-in. An Owner may keep, but not choose again, a level the installation restricts to administrators.

For npm, NuGet and Ansible Galaxy, **Wiki visibility** gives the README and documentation a lower level; it opens by itself when the two differ.

### Format settings

Each format's own settings are on its page: [npm](../formats/npm.md#settings), [NuGet](../formats/nuget.md#settings),
[OCI](../formats/container-images.md#settings), [Debian](../formats/apt-packages.md#settings),
[Ansible](../formats/ansible-collections.md#settings). Generic has none.

## Members of a virtual repository

![The members of a virtual npm repository: the repositories available, the members in their resolution order and the deployment target](../shots/virtual-members.light.png)

A virtual repository asks its members, local and remote repositories of its project and format, in order; the first answer wins.
**Default deployment target** names the local member that takes a publish; **None** makes it read-only. **Explain a path** shows what each member does with a path.

A member may also be a registry of the project Upstream, written `upstream/<key>` (`upstream/npmjs` after your local npm repository).
One an administrator has not switched on stays in the list as a placeholder and is skipped:

| Badge | What to do |
|---|---|
| **Not switched on**, **Switched off** | Ask an administrator; the virtual repository needs no change |
| **No longer offered** | Remove the member |

A client asking for a name only the placeholder would serve gets `404` with that reason. Who reads through the member is the registry's
own level ([Upstream registries](upstream-registries.md#who-reads-a-registry)).

## Protection against dependency confusion

In a virtual repository with a local and a remote member, a public package could stand in for an internal one of the same name.

| Defence | What it does |
|---|---|
| Namespace claim of a local repository | A claimed name resolves only from the claimant: in the virtual repositories containing it, or in all of the format and refused at its remotes; a first publish claims it |
| Shadowing check | A first publish of a name a remote member serves needs a claim or `manage` (`403 shadows_remote_package`). A change, switch-on or claim removal that shadows lists the names first, audited |
| Pin rule of a virtual repository | Package names come only from the listed members |

A virtual repository with local and remote members, no pin rule, no claim and the first-publish claim switched off carries the
warning `dependency_confusion_unprotected`.

Client audits through the claimant, or a virtual repository holding it, omit the name's public advisories; audits elsewhere report them.

## Settings that are set through the API

Pin rules, package ownership and these members have no field. The closed section **API** shows the
**Stored document**; change it with `PATCH` and `If-Match` ([Management API](../reference/api.md#repositories)).

| Member | What it sets |
|---|---|
| `local.packageOwnership` | `enforce` (default where packages have names): after the first publish only owners, `manage` holders and administrators change a name |
| `local.autoClaim` | Whether a first publish claims the name; on where packages have names |
| `priorityMember` of a local or remote repository | Asked first in every virtual repository that lists it |
| `virtual.mergedMetadataTtlSeconds` | How long merged package documents are kept |
| `remote.connectTimeoutMs`, `readTimeoutMs` | Timeouts of upstream requests |
| `remote.cacheFillAction` | What a caller needs besides `read` to fill the cache; `deploy` leaves it to deployers |
| `remote.cache.maxStaleSeconds`, `availability.failureThreshold`, `circuitOpenSeconds` | Expired metadata served while the upstream fails; when it counts as down |
| `remote.integrity`, `remote.limits`, `remote.sourceNetwork`, `remote.outboundProxy` | Checksum and content-type policy, size and concurrency bounds, the source address, the proxy |

## After a restore

A restore returns repositories to the restore point, then re-applies what narrowed them since: patterns, pin rules, members taken
out, claims, and stricter ownership, security, delivery and download-link settings.
How a repository talks to its upstream is not re-applied ([Known limitations](../operate/limitations.md#backup-and-restore)). A
repository that could otherwise serve more than before is disabled and listed as `suspended`: correct it and enable it again
([Backup and restore](../operate/backup-and-restore.md)).

## Edit, disable or delete

Each section of the settings page has its own **Save changes**. If someone saved in between, **Changed by someone else since you
opened it** offers **Copy my changes**, **Reload (discard mine)** and **Overwrite**.

**Advanced**, last, holds **Disable repository**, **Move to another project** ([Projects](projects.md)) and **Delete repository**.
A disabled remote repository keeps its cache: **Delete cache** there empties it in a background job and needs `delete`
([Permissions](permissions.md#actions)); without the right to change the settings, **Advanced** shows it alone.
A disabled remote repository keeps its cache; while it holds files, **Delete cache** there removes them after a question, in a
background job, and the repository fetches them from its upstream again once it is enabled. It needs `delete` on the repository
([Permissions](permissions.md#actions)); someone who holds it through a policy but may not change the settings, and anyone who holds it
on a well-known registry that is off, finds **Advanced** with **Delete cache** alone.
Deleting asks for the key and a recent sign-in, and is final. A repository still a member or target of a virtual repository is
refused; **Delete** in the list's row menu then offers **Also remove it from the virtual repositories that include it**. A local or
remote repository's content goes in a background job; the key is free again when it ends.

## File operations

The repository's page uploads generic files ([Generic files](../formats/files.md)) and npm, NuGet, Debian and Ansible packages; OCI images are pushed. Only an administrator removes items outside the include patterns or in a disabled repository (`DELETE …/items`,
[Management API](../reference/api.md#items)).
