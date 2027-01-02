# Outbound proxies

Send what Quader fetches from the internet through your HTTP proxies: a default for remote repositories, one for everything else, and
named proxies per repository.

## What uses which proxy

| What Quader fetches | Proxy |
|---|---|
| A remote repository with **Outbound proxy** at **Installation default** | The default for **Remote repositories** |
| A remote repository with a named proxy | That proxy |
| A remote repository with **No proxy** | None |
| Vulnerability data, the sign-in keys of identity providers and CI systems, everything else | The default for **Everything else** |
| The object store | Its own proxy of the configuration (`storage.object_store.http.proxy_url`, with `proxy_credentials_file` for its user and password), never one of these |

Where a scope has no default, Quader connects directly, or through `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` of its pods when
`proxy.outbound.proxy_from_environment` is on. A change reaches every replica within seconds, without a restart.

## The settings page

**Who:** holders of `settings:read` see the page; `settings:write` creates and changes proxies after a recent sign-in, and deletes them
**Where:** **Admin area › Settings › Outbound proxies**, linked from **Settings › Storage**

The list shows each proxy's name, address, what it is the default for and how many remote repositories name it.

![The list of outbound proxies: corp-egress is the default for remote repositories, partner-gateway for everything else and named by two repositories](../shots/outbound-proxies.light.webp)

**New outbound proxy** opens the form, and a proxy's name opens the same form with its values:

| Field | Value of a new proxy | What it does |
|---|---|---|
| **Name** | empty | Lower-case letters, digits, dots, hyphens and underscores, at most 64; fixed once created |
| **Address** | empty | `http://` or `https://`, a host and a port, such as `http://egress.example.com:3128`; nothing else |
| **Username**, **Password** | empty | Sent to the proxy alone as `Proxy-Authorization: Basic`; an upstream never sees them. The password is sealed and never shown again |
| **Default for** | neither | **Remote repositories**, **Everything else**, or both; each has at most one proxy |
| **Details › Hosts reached without the proxy** | none | One host or pattern per line (`*.internal.example.com`), at most 256 |

![The form of the proxy partner-gateway: address, username, a stored password, Default for and the details with two hosts reached without the proxy](../shots/outbound-proxy-editor.light.webp)

If Quader asks you to sign in first, the form keeps your entries but the password.

A changed address (`http` or `https`, host or port) asks for the password again: Quader does not send a password given for one proxy to another.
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
(`CONNECT`), so the proxy sees the host and port, not the request. A proxy at an `https://` address must show a certificate Quader trusts
([TLS and certificates](../operate/tls-and-certificates.md)) and gets no client certificate: a proxy that insists on one cannot be used.
A download that fails for either reason answers `outbound_proxy_tls_failed`; the server's log names the proxy.

## A contact address for registries that ask

**Who:** holders of `settings:write`
**Where:** **Admin area › Settings › General › Contact address for public registries**

Packagist asks every client for an address it can write to when its requests cause a problem, and may block a client that sends none.
Enter one plain address, such as `registry-contact@example.com` *(example)*; empty, the default, sends none.

- It goes to Packagist's own hosts with every request, also from a team's own remote of Packagist, and to no other host.
- Use a shared mailbox: Packagist's operators see the address. Quader does not check that it exists.
- A remote with a custom header `User-Agent` *(example: `acme-build (mailto=ops@acme.example)`)* sends that instead.
- A registry that asks says so under **Address** on [its page](upstream-registries.md#address-and-account). The audit log records each
  change.

## Stop every remote at once

**Who:** holders of `settings:read` see the state; `settings:write` switches it, also in read-only maintenance, never with a CI token
**Where:** **Admin area › Settings › Storage**, the section **Offline**

In an incident, such as a compromised upstream, stop every remote repository from contacting its upstream with one switch. Stored
content stays served; anything else answers `404 not_cached_offline`, mirrors fetch nothing and **Test connection** answers offline.
Vulnerability data and the sign-in keys of identity providers and CI systems are still fetched.

| Part | What it does |
|---|---|
| Status | **Off**, **On**, or **On, by the Helm configuration**; when on, when and by whom it was switched on |
| **Stop every remote repository from contacting its upstream** | Off by default; saving it on asks for confirmation first |
| **Reason** | Optional, at most 500 characters; shown on the page and in the audit log |

Every replica follows within two seconds. Switching on is kept through a restore of a backup; switch it off when the incident is over.
While the Helm configuration sets `proxy.global_offline: true`, the section says so and offers no switch: the configuration wins
([Configuration](../reference/configuration.md)). Scripts use `PUT /api/v1/system/proxy-offline` with `If-Match`
([API](../reference/api.md)).

See also: [Remote repositories](remote-repositories.md), [Client certificates](client-certificates.md), [Security overview](../operate/security-overview.md).
