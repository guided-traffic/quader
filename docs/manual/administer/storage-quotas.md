# Storage quotas

A storage quota bounds what a project or one of its repositories stores; without one, only the size of each upload is bounded.

```mermaid
flowchart LR
  accTitle: Where a storage quota is checked
  accDescr: An upload, publish or push is checked against the repository's quota and then the project's before its body is sent; at either quota it is refused with 507. A remote repository's cache fill is never checked, but its bytes count in the project's size.
  U["Upload, publish, push"] --> R{"Repository's quota"}
  R -->|"room"| P{"Project's quota"}
  R -->|"reached"| X["507 quota_exceeded"]
  P -->|"reached"| X
  P -->|"room"| S["Stored"]
  F["Remote cache fill"] -->|"never checked, counts"| S
```

- **Who:** an administrator (`limits:write`) sets a project's quota; the project's Owner sets a local repository's.
- **Where:** the project's **Settings › Storage quota**; a local repository's settings, **Storage quota** in the advanced part.

| Quota | Counts | Empty |
|---|---|---|
| A project's | The gross **Size** of all its repositories, each file in full, remote caches included | No quota |
| A repository's (local only) | The repository's gross **Size** | No quota; the project's still applies |

## What happens at the quota

- Every upload, publish and push to the repository, or to any repository of the project, is refused with `507 quota_exceeded` before its
  body is sent. The message names the quota, what is held and who can raise it; docker and other OCI clients show it as a size error
  (`413`). npm retries twice, so `npm publish` fails after about 70 seconds.
- Downloads, deletes, cleanup and moves go on. Nothing is deleted for you.
- From 80 % the repository's page shows a line with the figure and, where its **Cleanup** rules have scheduled deletions, how much they
  would free. The lists show a meter beside **Size**.
- A remote repository's cache still fills and counts. A project can therefore hold more than its quota through its remotes; its settings
  say how much of it is cached content.

## Free space

Delete what is no longer needed, or let the repository's [cleanup rules](cleanup-rules.md) run. A lower quota than what is held is
accepted: uploads stay refused until the project or repository holds less.

## Limits

- Uploads already running when a quota is reached may pass it slightly.
- A quota is at least 1 MiB. There is no default quota for new projects.
- The installation's own limit, the stated capacity of its store, is the [capacity guard](../operate/storage.md#capacity).

The API is in the reference ([projects](../reference/api.md#projects)); the code in [Error codes](../reference/error-codes.md).
