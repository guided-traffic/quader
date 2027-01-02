# Download limits and usage

See what every caller downloads, set how much each may take at the instance, a project and a repository, and lift a block.

![Admin area, Download limits, tab Rules: the rules of the instance in the order Quader tries them, each with its caller and profile](../shots/download-limits-rules.light.webp)

## The model

**Who:** admin changes the instance's limits, security-admin and auditor read them; a project's Owner sets the project's own
**Where:** **Admin area › Identity › Download limits** and **Usage**; the project's **Usage** and **Settings**

Every request to a repository's address is charged to a caller: a user (sessions and personal tokens together), a technical token, a CI
project, a ClamAV installation's client certificate, or an anonymous address (IPv4, or an IPv6 `/64`). What a copy
out of a remote still fetches upstream is charged to who started it.

| Figure | At the limit |
|---|---|
| Requests per second (with a burst) and per hour | `429` with the time to wait; a refused request does not count |
| From the cache, MB per second; from the upstream, MB per second | The transfer is slowed |
| From the cache, GB per hour; GB per day | `429` before the next download starts |
| From the upstream, GB per hour; upstream requests per hour | Cached content is served, what needs the upstream refused |
| Parallel transfers | A further one waits up to 10 seconds, then `429`. Each layer or package is one. Per replica, a caller gets at most half of an endpoint's `max_in_flight` |
| Refused requests per hour | Blocked for the block time. Refusals of access, failed credentials and unknown repositories count; a `429` does not |

A **profile** is a named set of these figures; an empty figure is unlimited. A **rule** gives a profile to a caller at a place,
optionally changing single figures. Internal accounts and a project's Owners read its note. Quader tries the repository's rules,
then the project's, then the instance's; at each place a rule for the caller, else its groups (users and technical tokens; per figure the most generous), else the rule of its kind. An
administrator is decided at the instance alone. A remote repository also has
**ceilings**: what all anonymous and all signed-in callers may fetch from its upstream together per hour.

## The built-in profiles

Without other rules a signed-in user gets **Standard**, a technical token and a CI job **Technical**, an anonymous caller
**Anonymous**, an administrator **Unlimited**.

| Figure | Anonymous | Restricted | Standard | Technical | Bastion: anonymous | Bastion: signed-in |
|---|---|---|---|---|---|---|
| Requests per second, burst | 50, 2,500 | 50, 2,500 | 200, 4,000 | 1,000, 20,000 | 50, 2,500 | 200, 5,400 |
| Requests per hour | 180,000 | 180,000 | 720,000 | 2,000,000 | 180,000 | 720,000 |
| From the cache | 100 MB/s, 30 GB/h | 100 MB/s, 50 GB/h | 250 MB/s, 300 GB/h | 1,250 MB/s, 3,000 GB/h | 100 MB/s, 30 GB/h | 250 MB/s, 160 GB/h |
| From the upstream | 50 MB/s, 20 GB/h | 50 MB/s, 20 GB/h | 125 MB/s, 100 GB/h | 250 MB/s, 500 GB/h | 50 MB/s, 9 GB/h | 125 MB/s, 20 GB/h |
| Upstream requests per hour | 3,000 | 3,000 | 20,000 | 100,000 | 5,200 | 12,000 |
| Parallel transfers | 64 | 64 | 250 | 1,000 | 270 | 340 |
| GB per day | 200 | 200 | 1,000 | 30,000 | 220 | 1,300 |
| Refused requests per hour | 300 | 300 | 1,000 | 5,000 | 300 | 1,000 |

The last two apply at a [Bastion](../bastion/limits-and-blocking.md) alone; its upstream is the main installation.

Anonymous, Restricted and Standard may use their rate all hour. On the internet, lower the rate of Anonymous, not
its hour: once used up, a lower hour ends every build behind an address.

A large company's normal use never meets them: **Standard** takes two cold installs of 4,000 npm packages an hour, **Technical**
twenty parallel cold CI jobs of 475 packages each.

> [!WARNING]
> Docker Hub allows an address without an account 100 pulls in six hours; each first pull through a remote is one. A Docker Hub remote
> without an account starts with a ceiling of 380 upstream requests an hour for anonymous callers: change or empty it in its
> **Settings › Download limits**. It goes with an account. For a busy remote add a paid one.

## Audit and Enforce

- **Enforce**, the default: the limits refuse and slow.
- **Audit**: everything is counted, nothing refused or slowed on the package addresses; the overview shows who **Would have
  been limited**. Even an anonymous caller of a public remote sends unlimited requests. The rate limits of
  the management API, sign-in and token endpoints hold in both modes.

**Switch to Audit…** and **Switch to Enforce…** are the administrator's and ask for a recent sign-in. The second first shows
what the last 24 hours would have been in Enforce.

## The usage overview

**Usage** lists every caller of the period with its requests, bytes from the cache and the upstream, upstream requests, refusals and
**Now**, the tightest limit's highest share over the last hour or day. **Close to the limit** starts at 70 %. Filter, sort, and **Export CSV**.
A caller's page shows its limits per place and their rule, **Explain for a repository**, the last 24 hours,
its usage per repository and credential, and **Lift block**.

A project's Owner sees the same for the project's repositories and opens their callers of the last 30 days; **Usage of this repository** in a repository's settings narrows it.
Single callers' usage is kept 30 days, then daily sums per repository and kind of caller.

## Set limits

| Tab | What it holds |
|---|---|
| **Rules** | The instance's rules in the order tried. **Add rule**: **Applies to** (a user, group, token, CI project, an address or range, or every caller of a kind), **Profile**, **Change single figures**. The built-in rules change but stay. **Block time after too many refused requests**, 1 to 1,440 minutes |
| **Profiles** | Figures in MB and GB (1 GB is 1,000,000,000 bytes). A profile a rule or a maximum uses cannot be deleted |
| **Projects** | A project's **maximum** lets its Owners go above the instance's values, up to it |
| **Blocks** | The callers blocked now, with **Lift** |

An Owner sets limits in the project's **Settings › Download limits** and in a repository's (with a remote's ceilings). A rule above the
allowed value is refused with the most it may be; a lowered maximum lowers the rules above it. An Owner's rule names a token of the
project's service accounts, or a token or CI project that used the project in the last 30 days; for another, an administrator adds it.
A project and its repositories hold up to 1,000 rules. A technical token's limit is set on its
service account's page ([Managing tokens](tokens.md)).

## An upstream's limit per minute

**Who:** the project's Owner, and holders of `repositories:write-config`

Some registries limit one address's requests a minute. **Requests to the upstream per minute, at most** in a remote's
**Upstream details**, or on a registry's page under **Address**, spreads what Quader sends, its background downloads included. Empty is no
limit, the default of every remote but Chocolatey's community repository, which starts with 15.

| A request beyond the number | What happens |
|---|---|
| For something stored | Served at once |
| For something not stored | Waits up to 10 seconds, then `503 upstream_paced` with the time to wait |
| Of a mirror or a download ahead | Goes on when clients leave room |

Remotes of one upstream host share it, so give each a number. What an upstream allows per hour is for the ceilings.

## What the limits leave alone

The limits bound how much a caller takes, never what it may read ([Permissions](permissions.md)). A user's own view:
[Your usage and download limits](../use/usage-and-limits.md). Through the API: [Management API](../reference/api.md#limits).
