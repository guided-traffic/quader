# Admin dashboard

Read the installation's state at a glance: its roles and their load, its dependencies, and how much content and how many principals exist.

![The admin dashboard: the instance bar with its state and replicas, the running version beside the newest one, and the card of a role with its load](../shots/admin-dashboard.light.webp)

The dashboard reads itself again every 15 seconds; **Pause automatic refresh** stops that. Projects and repositories are not in the admin
area: they are under **Your work**, for administrators too.

## What it shows

**Who:** holders of `settings:read` (admin, security-admin, auditor); without it, **Admin** opens the first admin screen you may use
**Where:** **Admin** in the top bar

| Part | What it says |
|---|---|
| Instance bar | The worst state first, in the words of [System status](../operate/monitor.md#system-status) (**No ready replica of the role …**, **Degraded**, **All roles ready**), storage connections unreachable or detached, **Deletions paused** (a link to **Settings › Storage**), **Replicas are being replaced** during an update; then the **Base URL** and the ready replicas |
| **Version** | The running version and the day it was built, the newest released one with its day and its **Release notes**, and how the two stand ([Check for newer versions](#the-check-for-newer-versions)). While an update rolls out it says which versions the replicas run |
| **Components** | A card per role a replica runs (`api`, `packages`, `worker`; `all` on a development installation) with the figures below |
| **Dependencies** | PostgreSQL, Valkey and **Storage**, each with its readiness check over the live replicas; **Storage** with the six tiles of [Storage](../operate/storage.md#the-summary) |
| **Content and access** | **Artifacts** first: how many, their **Size (gross)** and what the store keeps of them, **Stored (deduplicated)**; then repositories by class, packages and versions, endpoints, Bastions, projects, users, groups, service accounts and active tokens; **View repositories**, **View projects**, **View users** and **View tokens** lead on |
| Operations, under Content and access | **Jobs running**, **Jobs queued**, **Jobs failed in 24 hours**; **Last backup** (**Overdue** past 1.5 times the expected interval; the newest verification's findings, **Not verified** or **Target behind**); the active key of the stored secrets |

| Figure of a role | What it is |
|---|---|
| **N of M ready** | Ready replicas against the live ones |
| **Nodes** | Kubernetes nodes the ready replicas run on; left out outside Kubernetes |
| **Requests**, **Server errors** | Requests per second on the client listener, and those answered `5xx` per second |
| **Latency p95** | The worst replica's 95th percentile |
| **In flight** | Requests being answered now |
| **CPU**, **Memory** | Cores in use against the cores the replicas may use; memory against the containers' limits |

## How to read the figures

- Each replica measures its figures since its last heartbeat (every 10 seconds, `system.heartbeat_interval`); the card sums them, but
  for the latency. A replica that has not reported yet is left out and the card says how many did; one whose heartbeat is older than
  `system.heartbeat_stale_after` is lost ([`system`](../reference/configuration.md#system)).
- **Size (gross)** counts every file of every repository in full; the projects' and the repositories' **Size** add up to it.
  **Stored (deduplicated)**, and **Stored** on the **Storage** card, count each distinct content once, however many repositories hold
  it; neither is what the object store bills.
- An artifact is what a client asks for: a version of a package (an image's tag with all its layers, an npm version, a Debian package's
  version), and a file of a generic repository.
- Counts are reused for 30 seconds; the line under the cards says when they were taken.
- The figures are the current state. For trends and alerts use the metrics ([Monitor](../operate/monitor.md#metrics)).

## The check for newer versions

Once a day Quader reads the list of versions in its public Helm chart repository and shows the newest one in the
card **Version**. It installs nothing. The request says nothing about your installation, not even its version. It goes through the
outbound proxy of the scope **Everything else**, if you have one ([Outbound proxies](outbound-proxies.md)).

| Where | How | Then |
|---|---|---|
| The chart's values | `config.system.release_check: never` *(example)* | Wins; read-only in the admin area, the API and Terraform; `daily` keeps it on |
| **Admin area › Settings › General › Check for newer versions** | **Look for a newer version of Quader once a day**, **Save changes** | Off: nothing is fetched. On: a check runs at once |
| Terraform | `resource "quader_release_check" "this" { enabled = false }` *(example)* | As the admin area; a change there lasts until the next apply, and destroying the resource leaves the switch as it is |

| The card says | What to do |
|---|---|
| A newer version is available | Read its release notes, then [upgrade](../operate/upgrades.md) |
| The newest version could not be checked | The sentence names the reason. Without a way to the internet, turn the check off, or point `config.system.release_index_url` at a mirror of the index |
| This version is newer than the newest one listed | The list is older than your release: minutes after a release, or a mirror that is behind |

To check now, run the task `release-check` under **System status** ([Background work](background-work.md)).
