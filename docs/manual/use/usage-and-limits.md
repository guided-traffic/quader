# Your usage and download limits

See what you downloaded and which limits apply to you, and read what a refused or slowed download means.

## What a download limit is

An installation can limit, per caller, the requests per second and per hour, the bytes per hour and day from the cache and from a
remote's upstream, the transfers at once and the refused requests per hour. Your browser sessions and your personal tokens share one
budget; a technical token and a CI project each have their own.

In the mode **Enforce**, where every installation starts, the limits apply. In **Audit**, which an administrator can choose, everything
is counted and shown and nothing is refused; your page then says "Limits are counted, not applied yet."

## Your usage page

User menu › **Settings** › **Usage**. The period buttons at the top change the tables **By repository** and **By credential**.

![The Usage page: the period buttons and your limits at the instance, each figure with a bar of what you used](../shots/usage-page.light.webp)

| Part | Shows |
|---|---|
| **Your limits** | A block per place whose rule applies to you, where it comes from, and every figure: used against the limit, **Close to the limit** from 70 %, **Limit reached**, **Unlimited** |
| **By place** | Only after downloads through a Bastion: what you took here, through each Bastion and in all |
| **Explain for a repository** | Step by step, which rule applies to you in that repository and why, and its limits |
| **Last 24 hours** | Your requests and bytes in five-minute steps, marks where something was refused; **Show as table** |
| **By repository**, **By credential** | What you downloaded per repository, and per session and token |

When you ask a remote repository about a version without downloading it, the remote downloads it in the background, charged to you.

## When a download is refused

The client gets `429 Too Many Requests` with the time to wait; npm, Docker, Podman and curl show the reason.

| Limit | What happens |
|---|---|
| Requests per second or hour | Refused with a short wait; a refused request does not count, so the next one after the wait is admitted |
| Bytes per second | Slowed down; nothing fails |
| Bytes per hour or day | The next download is refused until the hour or the day has room; a running one finishes |
| From the upstream | What is cached is still served |
| Transfers at once | A further one waits up to 10 seconds, then is refused. Each layer or package is one transfer |
| Refused requests | After too many in an hour (names you may not read, repositories that do not exist), every request is refused for the block time; a 429 is not counted |

The built-in limits take normal use: a pull of an image of 40 layers or an install of hundreds of npm packages
([Download limits](../administer/download-limits.md)).

A download in the browser that a limit refuses shows a notice with **See your usage**; the page stays as it was.

### What your client shows

| Client | At a request limit | At a byte limit |
|---|---|---|
| npm 11 | Retries and succeeds | Retries twice, then `npm error 429 … Try again in 60 minutes.`; exit 1 |
| .NET SDK 10 | Retries about once a second and succeeds | `429 (Too Many Requests)` without the reason; exit 1 |
| Docker 29 | `error from registry:` and the reason, no retry; exit 1 | The same |
| Podman 5.8 | Waits as told and succeeds | Waits up to 60 s per try for about 16 to 20 minutes, then fails with the reason |
| APT 3.0 | Retries and succeeds | Retries three times, then `429 Too Many Requests` without the reason; exit 100 |
| ansible-galaxy 2.17, 2.21 | `HTTP Code: 503` with the reason, no retry; exit 1 | `HTTP Error 503` without the reason; exit 1 |
| Terraform 1.5, 1.17; OpenTofu 1.13 | Not measured | `Could not download module …: bad response code: 429.` without the reason, no retry; exit 1 |

Measured on 2026-11-20 with each client's defaults, Terraform and OpenTofu on 2026-12-11; the ansible-galaxy byte limit is derived from its source, not run. Where a client
hides the reason, `curl -sS <address>` prints it, and your **Usage** page shows it.

> [!TIP]
> A client that honours the wait, such as Podman, holds a CI job until the hour or day has room. Give the job its own timeout:
> `timeout:` in GitLab CI, `timeout-minutes:` in GitHub Actions.

For more than your limits allow, ask an administrator or the Owner of the project.
