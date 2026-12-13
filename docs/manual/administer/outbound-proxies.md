# Outbound proxies

Send what Quader fetches from the internet through your HTTP proxies: one default for remote repositories, one for everything else, and
a named proxy a remote repository picks for itself.

## What uses which proxy

| What Quader fetches | Proxy |
|---|---|
| A remote repository with **Outbound proxy** at **Installation default** | The default for **Remote repositories** |
| A remote repository with a named proxy | That proxy |
| A remote repository with **No proxy** | None |
| Vulnerability data, the sign-in keys of identity providers and CI systems, everything else | The default for **Everything else** |
| The object store | Its own proxy of the configuration (`storage.object_store.http.proxy_url`), never one of these |

Where a scope has no default, Quader connects directly, or through `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` of its pods when
`proxy.outbound.proxy_from_environment` is on. A change reaches every replica within seconds, without a restart.

## The settings page

**Who:** holders of `settings:read` see the page; `settings:write` creates, changes and deletes proxies
**Where:** **Admin area › Settings › Outbound proxies**, linked from **Settings › Storage**

The list shows each proxy's name, address, what it is the default for and how many remote repositories name it. **New outbound proxy**
opens the form:

| Field | Value of a new proxy | What it does |
|---|---|---|
| **Name** | empty | Lower-case letters, digits, dots, hyphens and underscores, at most 64; fixed once created |
| **Address** | empty | `http://` or `https://`, a host and a port, such as `http://egress.example.com:3128`; nothing else |
| **Username**, **Password** | empty | Sent to the proxy alone as `Proxy-Authorization: Basic`; an upstream never sees them. The password is sealed and never shown again |
| **Default for** | neither | **Remote repositories**, **Everything else**, or both; each has at most one proxy |
| **Details › Hosts reached without the proxy** | none | One host or pattern per line (`*.internal.example.com`), at most 256 |

A changed address to another host asks for the password again: Quader does not send a password given for one proxy to another.
Give a proxy that takes a password an `https://` address where it offers one: to an `http://` proxy the password travels unencrypted.

A proxy a remote repository names cannot be deleted: the refusal names the repositories. Every change is recorded in the audit log as
`outbound_proxy.created`, `outbound_proxy.updated` (with the changed fields, never a password) or `outbound_proxy.deleted`.

## A remote repository's proxy

**Who:** holders of `repositories:write-config`; a project's Owner keeps **Installation default**, or the proxy an administrator chose
**Where:** the repository's settings, **Upstream › Upstream details › Outbound proxy**

The field holds **Installation default** until you choose **No proxy** or a named proxy. **Test connection** goes through the proxy you
chose and names it in its result.

## What the proxy does not change

Quader checks the address a request goes to before it hands the request to a proxy: an upstream in a range of
`proxy.outbound.address_policy.deny_cidrs` stays refused through a proxy too. An `https` upstream is reached through a tunnel
(`CONNECT`), so the proxy sees the host and port, not the request.

See also: [Remote repositories](remote-repositories.md), [Security overview](../operate/security-overview.md).
