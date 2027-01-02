# Mirror an upstream

Store an upstream's packages before anyone asks for them: what a mirror copies, its bounds, its passes and its state.

- **Who:** holders of `repositories:write-config`; without it, the project's Owner may pause a mirror or turn it off
- **Where:** the settings of a [remote repository](remote-repositories.md), section **Mirror**
- **Formats:** those with a mirror in [What works with which format](../reference/formats.md#remote-repositories)

A remote repository in the mode **Pull-through**, the default, stores what clients ask for. In the mode **Mirror** it also stores, in
background passes, every package the remote's [delivery rules](../security/remote-curation.md) deliver and the bounds below admit. To
store single packages or versions ahead, use [downloads and syncs](remote-downloads.md) instead.

![The section Mirror of a remote: Scheduled, the buttons Pause and Run a pass now, the last complete pass with its counts and the next one](../shots/remote-mirror.light.webp)

## Switch a mirror on

1. In the remote's settings, open **Mirror** and choose **Mirror**.
2. Enter **Mirror only these packages**, a **Storage limit in bytes**, or both.
3. Save. The first pass reads everything in scope; **Mirror status** shows it.

A well-known registry's mirror needs a bound: patterns that each start with a literal part (`@types/*`, not `*` or `@*/*`), or a storage
limit. Otherwise it is refused; a mirror of any other upstream without a bound is saved with a warning.

| Setting | Default | Range |
|---|---|---|
| **Mirror only these packages** | empty | up to 100 names or patterns, one per line |
| **Storage limit in bytes** | empty: none of its own | at least 1,048,576 |
| **Versions per package** | 0: all; of a VS Code extension the newest alone | 0 to 10,000 |
| **Include prerelease versions** | on | |
| **Pass interval in seconds** | 3600 | 300 to 604,800 |
| **Full pass interval in seconds** | 604800 | 0, or 86,400 to 7,776,000 |
| **Discovery** | **Automatic** | **Change feed**, **Listing**, **Names list** |
| **Concurrent fetches** | 4 | 1 to 64; clients come first |
| **Paused** | off | no pass starts |

**What an empty list and a `*` mean depends on the upstream**, and the hint under the field says it. Where the upstream lists its packages,
an empty field mirrors every delivered package. Elsewhere it mirrors only the packages the repository already holds and those its
delivery rules allow by name, and a line with `*` is searched for, or mirrors nothing.

A format can add settings of its own, such as the tags of [container images](../formats/container-images.md) or the suites of
[Debian](../formats/apt-packages.md). Another upstream address restarts the mirror with a full pass at once.

## The status of a mirror

**Mirror status** refreshes itself:

| State | Meaning |
|---|---|
| **Off** | Pull-through; no pass runs |
| **Paused** | No pass starts |
| **No bound** | A well-known registry without patterns or limit: no pass runs |
| **Scheduled** | The next pass starts when due |
| **Running**, **Waiting** | In progress; **Waiting** after a rate limit, a failure or a release |
| **Bound reached** | The storage limit, a quota or the store's capacity stops additions |
| **Failing** | Three passes in a row failed |

Under it stand the running, last and next pass, the last error, the waits for a rate limit (clients keep a limit's last tenth) and the
bound. Who may not read the configuration finds the status under the repository's facts.

- **Packages failed**, **Show them**: each package, newest first, with why, whether a pass retries it, and [its
  stages](remote-downloads.md#the-tab-downloads).
- **Versions left out**, **Show them**: what Quader cannot store, such as images in Docker's old format (schema 1) or with a layer outside
  the registry.

## Run a pass now

| Who | What |
|---|---|
| Holders of `repositories:write-config`, the Owner | **Pause**, **Resume**, **Run a pass now**; the button's arrow has **Run a full pass** |
| A Maintainer | **Run a pass now** and **Run a full pass** |

Without `repositories:write-config` the next pass can be asked for 10 minutes after the last one ended (`mirror_pass_too_soon`). A pass is the job
`mirror-pass` ([Monitor](../operate/monitor.md#jobs)). Two alerts watch mirrors: `QuaderMirrorFailing` and `QuaderMirrorStale`
([Runbook](../operate/runbook.md#remotes)).
