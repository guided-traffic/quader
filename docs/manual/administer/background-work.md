# Background work

Choose how many long downloads, mirror passes and index runs each worker does at once, and see how busy the workers are.

![The section Workers: the long-running work by its kind with what runs and waits, and two workers with their download speed](../shots/system-workers.light.webp)

## See what the workers do

**Who:** holders of `settings:read` (admin, security-admin, auditor)
**Where:** **Admin area › System › System status**, section **Workers**

| Work | What it is |
|---|---|
| **Downloads** | Files fetched before a client asks for them (a remote repository's tab **Downloads**), and the index of a remote |
| **Mirror passes** | Bringing a mirrored remote up to date |
| **Indexes** | Reading and writing the package lists of a repository |
| **Package contents** | Reading the file list and the changelog of a stored package |

| Figure | What it says |
|---|---|
| **Running** | What all workers do of this kind now |
| **Waiting** | What a free place would start at once; not a download that waits for its remote repository |
| **Download speed** | What the worker reads from upstreams, all its downloads together, over the last 10 seconds; without lists and indexes |
| **3 of 4** | The worker runs three of the four it may run at once |

The section reads itself again every 3 seconds while a worker works. A worker's name in Kubernetes stands under its number.

## Choose how many run at once

**Who:** holders of `settings:write` (admin)
**Where:** the column **At once on each worker**

Enter a number from 1 to the maximum under the field and select **Save changes**. The default is the maximum.

| When | What happens |
|---|---|
| You save | Every worker takes the number over within seconds, without a restart |
| The number is lower than what runs | Nothing is ended: what runs finishes, and nothing new starts above the number. Until then a worker shows **3 of 1** |
| A worker allows less than the number | It runs its own maximum |

| Raise it when | Lower it when |
|---|---|
| **Waiting** stays high while the workers are at their number | The downloads take too much of your internet connection |
| One large download holds up the others | The workers or PostgreSQL are at their limits |

- A higher number never asks one upstream for more at a time: that is the remote repository's `limits.maxConcurrentFetches`. Downloads of
  one remote may still wait while others go on.
- What a client asks for goes before background work, whatever the number.
- A change is the audit event `system.worker_slots_changed`; the API is `GET /api/v1/system/workers` and `PUT /api/v1/system/workers/slots`.

## Set the maximum

**Who:** whoever installs the Helm chart

```yaml
worker:
  slots:
    downloads: 4                     # default
    mirror: 2                        # default: mirror passes
    index: 2                         # default: indexes
    contents: 4                      # default: package contents
  slotsMemoryCheck: true             # default: refuse a maximum the memory cannot hold
  resources:
    limits:
      memory: 1792Mi                 # default
```

Every place needs memory while it is used, so the chart refuses a maximum that does not fit the worker's limit:

| Part | MiB |
|---|---|
| The worker itself | 64 |
| Each of `downloads` and `index` | 46 |
| Each of `mirror` | 32 |
| Each of `contents` | 70 |
| Two of the malware scan's model checks, which are 2 × malware scanners (one more counts, which runs during an update) × `config.malware.scanner.slots` (2) in all | 160 each |
| Each of the other model checks | 30 |
| The public web interfaces of the Bastions (the queue `default`) | 128 |
| The sum is at most | `config.runtime.memory_limit_ratio` (0.85) × `worker.resources.limits.memory` |

The defaults need 1432 MiB and fit from a limit of 1685 MiB; without the malware scan they need 812 MiB and fit from 956 MiB. Raise the
limit with the numbers, or add workers (`worker.replicaCount`).
More malware scanners need more memory in the worker too: 120 MiB each, counted at `autoscaling.maxReplicas` where the autoscaler is on.
Where image scanning runs in the worker, leave room for `config.vulnerabilities.images.memory_limit` too: the chart does not count it.

The check assumes that every job is at its peak at once. `worker.slotsMemoryCheck: false` switches it off; a pool of `worker.pools` may
set its own. The chart then installs, and `helm status` names each worker whose limit is too small.

> [!WARNING]
> With the check off, a worker whose long jobs all peak at once is killed by Kubernetes with everything it runs.

## Watch it with metrics

| Question | Query |
|---|---|
| How busy are the workers? | `sum by (queue) (quader_jobs_slots_busy) / sum by (queue) (quader_jobs_slots)` |
| How fast does each worker download? | `sum by (pod) (rate(quader_remote_upstream_download_bytes_total[5m]))`, bytes per second |
