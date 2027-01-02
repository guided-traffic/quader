# Trash can

Restore a deleted file, folder, version or image from its repository's trash can, or remove it for good.

![A repository's trash can: one row per deletion with who deleted it, its size and the days it is kept](../shots/trash-can.light.webp)

- **Who:** whoever may publish into the repository and delete from it restores; whoever may delete or manage it removes for good.
  A package that has owners is restored and removed for good by its owners and by whoever manages the repository. Every repository's trash
  can is the administrators'.
- **Where:** a local repository's **More actions** › **Trash can**; **Admin area › Trash can** for every repository.

## Restore a deletion

A deletion in a local repository goes to its trash can: a file, a folder, a version, an image with its tags, and what an upload
replaced. It stays there for the days an administrator set, then the next cleanup removes it for good. A remote's cache and a system
repository have none. Deleting asks first and says which of the two happens.

| Part | What it does |
|---|---|
| A row | One deletion, named by what was deleted (`lib 4.3`, an image's `app latest`, or the path), who deleted it, when, its size and how many more days it is kept |
| **Folder or path** | Shows the deletions under a path |
| The arrow before the name | The deleted path, the day it is removed, and its first eight files with their sizes; the fingerprint shows a file's SHA-256. **and N more files** opens a page with every file of the deletion |
| **Restore** | Brings the whole deletion back where it was; a large one, or one that first asks an upstream about the name, shows its progress in the row |
| **Restore and replace** | Offered when another file holds the path now; restores the deletion and sends that file to the trash can |
| **Delete permanently** | In the row's menu; asks, then removes the deletion for good |

A restore that cannot bring every file back says which and why in the row: another file at the path, a version published again, the
repository's patterns or its storage quota. Or the package has other owners, or a remote repository beside it serves the name. Where the
remote could not be asked, restore again later. If the repository claims names at the first publish, a restored version claims its name too. Where the restored
package now comes before a remote repository's, a notice above the list says so and how to undo it. A Hugging Face model or
dataset stays in the trash can when it was created again since, or would then have too many branches and tags.

## Settings and the whole installation

**Admin area › Settings › Storage**, section **Trash**; a change needs a recent sign-in:

| Setting | Starts at | What it does |
|---|---|---|
| **Keep deletions in the trash can** | On | Off: every deletion is final; what the trash can holds stays until its days run out |
| **Keep for (days)** | 14 | 0 to 365; the next cleanup after these days removes a deletion for good, 0 at the next cleanup. A change applies to what the trash can holds already |

**Admin area › Trash can** lists every repository's deletions with their repository. **Empty trash can** asks you to type `empty`, needs a
recent sign-in, removes every deletion for good and shows the job's progress.

A deletion Quader cannot remove for good stays and keeps no other. A notice above the list counts these, **Show only these** lists them, and
each says when the next attempt is; **Technical details** has the reason, for a report. Quader tries again by itself, at least once a day.
