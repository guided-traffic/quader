# Cleanup rules

Delete old versions by rules, once or on a schedule, at once or after a scheduled deletion that someone keeps or confirms.

![A repository's tab Cleanup: its rules, the versions they scheduled for deletion with Keep, and their runs](../shots/cleanup-tab.light.webp)

- **Who:** holders of `manage` see a repository's rules; `manage` and `delete` write and run them. Instance-wide rules are the role `admin`'s.
- **Where:** a repository's tab **Cleanup**; instance-wide rules under **Admin area › Settings › Cleanup rules**. The tab also lists the
  instance-wide rules that reach the repository, with what they scheduled in it; their runs are for administrators.

## Write a rule

**New cleanup rule** opens the editor. Its fields start at values you can keep:

| Part | What you choose | Starts at |
|---|---|---|
| **Which versions** | Every ticked condition must hold: not downloaded for N days, older than N days, all but the newest N of each package, not in the current major version, older patch levels of older minor versions, pre-releases only | not downloaded for 180 days, all but the newest 5 |
| **When** | **Permanently, on a schedule** (every day, every Sunday or a schedule of five fields, UTC) or **Once** (when saved, or at a date and time) | every day at 02:30 UTC |
| **Then** | **Schedule them for deletion** (deleted by the button, or at a time, or N days after being scheduled) or **Delete them at once** | scheduled, deleted by the button |

**Advanced settings** holds package, version or path patterns and a description; that of an instance-wide rule can be read by everyone
who manages a repository the rule reaches. For Conan it also offers **All but the newest** N **revisions of each version**: the rule
then deletes older recipe revisions with their binaries and keeps every version; it does not go together with the conditions that
compare versions.

A condition the format cannot answer is not offered: a format without **Cleanup by major or minor** in
[What works with which format](../reference/formats.md#packages-and-versions) has no major and minor order, a generic repository has files
instead of versions. A generic repository whose
**Module layout** is the Maven 2 layout ([Generic files](../formats/files.md#settings)) has versions in its own rules.

![The editor of a new rule for an npm repository](../shots/cleanup-editor.light.webp)

**Preview** shows how many versions the rule would hit, their size and the first of them, without changing anything, and how many it would
keep and why. A rule that deletes asks with these numbers before it is saved.

## What always stays

The newest version of every package, a version an npm tag names, the newest version of each Debian suite, and a version someone kept.
A Hugging Face remote keeps every commit a branch or tag names, until it learns that the upstream deleted that name, and a version withheld since a restore waits for an administrator.
On a local repository a deleted version goes to the trash can and is removed for good after its retention (14 days by default).
On a remote repository a deleted version is fetched again on the next request, unless the upstream no longer has it.
On a remote OCI or Ollama repository a rule deletes cached tags: a tag's layers go only where no other cached tag of the image or model
uses them.

## Scheduled deletions

A scheduled version shows **Deletion scheduled** on its package's version list and its page, with the time it is deleted; a version in
several repositories shows it beside each repository it is deleted from, under **Details**. A file shows it on its page and in its folder:
a generic file its own, a package's file its version's, as a link to that version. A file shows only a deletion that removes it: an
image's tag does, the manifest it names does not. **Keep**, for whoever may delete in the repository the
mark deletes from, removes the mark and keeps the version or file against that rule; the rule's page lists the kept versions, each
removable. Whoever manages that repository finds the rule's name beside the badge as a link to the rule. **Delete scheduled versions now** on the rule's page deletes the rest; each is checked again first, and one downloaded since
stays. The button and its texts name the rule's unit: **Delete scheduled tags now** for an OCI or Ollama repository, **Delete scheduled
files now** for a generic one.

By default three runs run at the same time in the installation; further ones wait as **Queued**. Ten may wait per project, and the
instance-wide rules have ten places of their own: a further **Run now** or **Preview** is refused (`cleanup_queue_full`) and a scheduled run
comes some minutes later. The projects take turns: another project's cleanup starts at the next free slot, and a project with several
waiting runs gets its turn again after it. An operator changes the numbers with `cleanup.max_concurrent_runs` and `cleanup.queue_size`.

Every run is listed with its counts and a **Report (CSV)** of what it selected, scheduled, deleted or kept. A cell a spreadsheet would
read as a formula starts with an apostrophe there, such as `'@acme/ui`. A version the rule matched
but one of the protections above keeps is counted as kept; **Details** of a run lists them behind **N versions kept**, each with why:

| Shown | Why it stays |
|---|---|
| The latest version of its package | the newest version of the package |
| Kept against this rule by a person | someone chose **Keep** |
| Withheld since a restore, for an administrator to decide | a restore withheld it |
| Named by the npm tag `next` | an npm tag names it |
| The newest version in `bookworm/main/amd64` | a Debian suite lists it as its newest |
| Named by the branch or tag `main` | a Hugging Face remote's branch or tag names the commit |

The report lists the first 10,000 kept versions of a run (`cleanup.max_kept_items_per_run`); the rest are counted, and the line under the
fold says how many. A version that was scheduled and is kept by the time it is due loses its scheduled deletion. **Disable all** under **Admin area ›
Settings › Cleanup rules** disables every rule and stops every open run at once: a waiting run ends at once, a running one before its next
batch.

## With a Bastion

Downloads a [Bastion](../bastion/run-a-bastion.md) serves from its cache count: each replica reports them every minute. Where the reports
are missing, "not downloaded for N days" deletes nothing in the repositories that Bastion serves, and the run lists each as skipped with the reason:

| The run says | What to do |
|---|---|
| The Bastion last reported more than 15 minutes before the run | Restore its connection; a Bastion that is gone for good: [disable or delete it](../bastion/run-a-bastion.md#disable-or-delete-a-bastion) |
| The Bastion lost its count of downloads within the rule's days | Nothing: a replica crashed or was killed before it reported. The rule deletes again once its days have passed since then |

Conditions that read no downloads are not held back.

## Related settings

- **Admin area › Settings › Storage › Untagged images**: how long an image that lost its last tag stays for pulls by its digest (90 days).
  A local OCI repository can keep a value of its own in its **Advanced settings**.
- A remote repository's upstream details: **Remove cached content no client used**, never by default.
