# Egress

Status: implemented in M0 for the outbound HTTP clients of the process: an address check at connect time for every purpose except
the object store, a deny list and an allow list, and the refusal of zoned IPv6 addresses. In M2 the upstream clients of remote
repositories use it: the proxy engine ([internal/proxy](../../internal/proxy)) answers a refused fetch `502 egress_denied`, counts it in
`quader_remote_egress_denied_total{repo}` and records the security event `proxy.egress_denied`, and the upstream test reports a
refusal as `egress_denied`. Credentials of a remote repository travel over `https` only, unless its upstream itself is `http`.

This page says which connections Quader opens to addresses that other parties name, which check applies to each, and where
the check does not reach. It describes the code of [internal/outbound](../../internal/outbound).

## Which connections are checked

The process builds its HTTP clients from one factory ([factory.go](../../internal/outbound/factory.go)), one client per purpose.
The address policy is on for every purpose except `objectstore`, and a Bastion's client of `bastion_main` comes from a factory of its own
whose policy denies nothing:

| Purpose | Address policy | Why |
|---|---|---|
| `oidc_discovery`, `jwks` | on | addresses an operator or a provider names: the login's identity providers and the CI issuers' discovery and keys ([ci/keys_fetch.go](../../internal/ci/keys_fetch.go)) |
| `webhook` | on | declared for the webhooks; no client of this purpose is built |
| `ci_provider` | on | the provider connections of `ci.providers`, which an administrator declares in the values: the token exchange, revocation and user endpoint of a connected account (R-AUTH-047) and the picker's reads of R-CI-038 ([browse](../../internal/ci/browse/browse.go)), at the connection's `api_url` only; https only, direct unless `use_outbound_proxy`, the connection's `ca_bundle_ref` beside the roots ([account/clients.go](../../internal/ci/account/clients.go)) |
| `agent_model`, `docs_search` | on | the assistant's model endpoint and the manual's search, at the addresses an administrator enters in **Settings › Assistant** or the configuration's `agent.docs_search_url`: `https`, or `http` to a loopback address, which the default deny list then refuses unless `allow_cidrs` lets it through; the endpoint's key only to its origin, no redirect followed; `agent.docs_search_url` verified against `agent.docs_search_ca_file` alone when that is set ([agent.md](agent.md#the-trust-of-the-docs-searchs-address), [wire_agent.go](../../internal/app/wire_agent.go)) |
| `release_check` | on | the chart repository index of `system.release_index_url`, once a day ([below](#the-check-for-newer-versions)) |
| `remote` | on | addresses that a repository's upstream, its redirects and its upstream metadata name, and the advisory provider of an npm audit forward (`Engine.Exchange`, [exchange.go](../../internal/proxy/exchange.go)); the clients are built in [proxy/upstream](../../internal/proxy/upstream/clients.go) |
| `remote` (the import command) | on | `quader admin import` builds its two clients, to the source registry and to the target repository, with the purpose `remote` and the policy of the process's `proxy.outbound`; the source's address and every file address it names are checked in the dialer ([import.md](import.md)) |
| `vuln_source` | on | the advisory sources of the vulnerability scanning, at the base URL of `vulnerabilities.sources`, and Grype's database, the listing at `vulnerabilities.images.database.url` (`https://grype.anchore.io/databases/v6/latest.json` by default) and the archive it names beside it, from the worker while the image scanning runs Grype ([vuln/sync/grypedb.go](../../internal/vuln/sync/grypedb.go), R-VULN-057; [vuln/sync/service.go](../../internal/vuln/sync/service.go), `Purpose`; [wire_vuln_sync.go](../../internal/app/wire_vuln_sync.go)) |
| `bastion_main` | **in effect off**: the Bastion builds its own factory with an empty deny list, so only a zoned IPv6 address is refused ([bastion/mainclient/client.go](../../internal/bastion/mainclient/client.go), `factoryClient`) | the main installation a Bastion asks is operator configuration (`bastion.main.url`) and may sit in a private range; see [H-446](../spec/bastion.md#h-446--the-connection-to-the-main-installation-is-not-under-the-egress-address-policy) |
| `objectstore` | **off** ([factory.go](../../internal/outbound/factory.go), `defaults`) | the endpoint is operator configuration and, in development, a local service; see [H-56](../spec/architecture.md#h-56--the-object-store-endpoint-skips-the-egress-address-policy) |

Every S3 client is of purpose `objectstore`, because each is built through `s3.NewFromFactory`
([blob/s3/client.go](../../internal/blob/s3/client.go)): the blob store and the journal shipper of the replicas, and, in the Jobs of the
backup lane, the backup target client (`backup.target`, [target.go](../../internal/blob/s3/s3target/target.go), `NewTarget`), the backup's read of
the blob bucket (`backup.source`, [backup_create.go](../../cmd/quader/backup_create.go)) and the journal reader of a restore and of the
post-restore ([journal/replay/open.go](../../internal/journal/replay/open.go), `OpenJournal`). None of them passes the address policy, so
the endpoint of `backup.target` is as unchecked as `storage.connections[].endpoint`.

The OTLP span export does not use the factory at all; it uses the SDK's transport ([H-53](../spec/operations-and-observability.md#h-53--span-export-bypasses-the-egress-address-policy)).

## How the check works

The check runs in the dialer's `Control` hook, after DNS resolution and before `connect`, on the literal address that is about to be
dialed ([policy.go](../../internal/outbound/policy.go), `control`; [factory.go](../../internal/outbound/factory.go), where the hook is set).
A name that resolves to a denied address is refused even when its first answer was public (a DNS rebinding). For a request through
an outbound proxy, Quader resolves the target itself and checks the addresses before it hands the request to the proxy
(`checkedProxy`); what the proxy connects to after that is not visible to Quader ([H-40](../spec/operations-and-observability.md#h-40--outbound-address-checks-are-weaker-through-an-outbound-proxy)).

The order of the rules in `check` ([policy.go](../../internal/outbound/policy.go)):

1. A **zoned IPv6 address** (`fe80::1%eth0`, `::1%1`) is refused, whatever `allow_cidrs` says. A zone scopes an address to one
   interface of this host, and `netip.Prefix.Contains` is false for every zoned address, so no CIDR rule would see it.
2. An **IPv4-mapped** IPv6 address is unmapped and checked as the IPv4 address (`::ffff:127.0.0.1` is checked as `127.0.0.1`).
3. An **allow** rule that contains the address permits it, even inside a denied range.
4. A **deny** rule that contains it refuses it.
5. An address of a **NAT64 prefix** of `address_policy.nat64_prefixes` (default the well-known `64:ff9b::/96`; the prefix of the
   cluster's DNS64 is added there) that is not decided by 1 to 4 is checked as the IPv4 address it embeds (`64:ff9b::a9fe:a9fe` is
   checked as `169.254.169.254`). The prefix has one of the lengths of [RFC 6052](https://www.rfc-editor.org/rfc/rfc6052), `/32`, `/40`,
   `/48`, `/56`, `/64` or `/96`, and the address stands right after it, bits 64 to 71 skipped (`embeddedIPv4`); any other length stops the
   start. An address of the local-use NAT64 range `64:ff9b:1::/48` in no listed
   prefix is refused, because nothing says where in it the IPv4 address stands; the refusal names `nat64_prefixes`.
6. A client of a remote of a format without package names whose `remote.privateAddresses` is off (`WithoutPrivateAddresses`,
   `checkPrivate`) refuses what 1 to 5 permitted in the **private ranges** `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`,
   `100.64.0.0/10` and `fc00::/7`, IPv4-mapped and through a NAT64 prefix too. `allow_cidrs` does not lift it: the flag is the
   repository's ([R-GENERIC-033](../spec/formats/generic.md#r-generic-033--remote-private-addresses-only-with-an-administrators-flag)).

Everything else is permitted. A refusal is an `EgressDeniedError` that names the address and the rule, and it counts in
`quader_outbound_egress_denied_total{kind}`. The proxy engine maps it to `502 egress_denied` ([classify.go](../../internal/proxy/classify.go)),
without naming the address in the answer.

## Outbound proxies

Built ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-037,
[ADR-490](../decisions.md#adr-490--the-outbound-factory-picks-a-named-proxy-per-request-from-the-replicas-snapshot)). Every client of
the factory picks its proxy per request (`selector` of [proxies.go](../../internal/outbound/proxies.go)) from the replica's snapshot of
the table `outbound_proxies`:

```mermaid
flowchart LR
  C["client of a purpose"] --> S{"selector"}
  S -- "WithDirect" --> T["target, dialed with the address check"]
  S -- "named / default of the scope" --> K["checkedProxy:<br/>resolve and check the target"]
  K -- refused --> X["egress_denied, nothing sent"]
  K -- permitted --> P["proxy, dialed with the address check;<br/>https: TLS without a client certificate;<br/>CONNECT + Proxy-Authorization: Basic"]
  P --> T2["target, connected by the proxy (H-40)"]
```

- **What a proxy receives.** The proxy's user and password go in `Proxy-Authorization` on the `CONNECT` of an `https` target, or on the
  request itself for an `http` target, and never to a target: Go's transport sets the header from the proxy URL alone. Through a
  `CONNECT` the proxy sees the target's host and port, not the request; for an `http://` target it sees the whole request, the
  repository's credential included. A client certificate never goes to a proxy: Quader makes the TLS connection to an `https://` proxy
  itself, with a configuration that holds none (`dialProxyTLS` of [route.go](../../internal/outbound/route.go),
  [Q-REPO-2270](../spec/repositories-and-proxy.md#q-repo-2270--quader-makes-the-tls-connection-to-an-https-proxy-itself-and-the-proxys-role-decides-what-a-dial-may-reach)).
- **Which proxy.** A remote's `outboundProxy.mode` (`direct`, `named`, `default`), else the default of the purpose's scope (`remote` →
  `repositories`, `objectstore` → none, every other purpose → `system`), else `proxy_from_environment`. A remote that names a proxy
  the replica does not hold fails the request; it is never sent directly. A host that matches a bypass pattern is reached directly.
- **The checks.** The target is resolved and checked before the proxy is used (`checkedProxy`). The proxy's own address passes the
  address policy like every dial. A remote whose `remote.privateAddresses` is off still dials the proxy a request takes on a private
  address, because an administrator set it there. The exemption is the connection's, not the address's: each round trip records its
  proxy (`route` of [route.go](../../internal/outbound/route.go)), and the same address as a target is refused.
- **Where the password lives.** Sealed in `outbound_proxies.password` (R-ARCH-021, re-sealed by `secrets-reencrypt`), or a reference to a
  file under `config_as_code.secrets_dir` whose folder binds the proxy's host
  ([data-and-secret-flow.md](data-and-secret-flow.md#a-reference-goes-only-to-its-domain)). A change of the scheme, host or
  port that keeps a sealed password is refused
  ([Q-REPO-572](../spec/repositories-and-proxy.md#q-repo-572--a-proxys-kept-password-does-not-follow-a-change-of-its-address)).
  The API reads it as `{"set": true}`; the audit names the members changed, never the value.
- **Who changes them.** `settings:write`, a session only after a recent sign-in to create or change one (R-API-007), not a CI provisioning token
  ([Q-API-538](../spec/api-and-ui.md#q-api-538--a-ci-provisioning-token-reads-the-outbound-proxies-and-does-not-write-them)); a project
  administrator without `repositories:write-config` keeps a remote on the installation default or on the proxy an administrator set
  ([Q-REPO-128](../spec/repositories-and-proxy.md#q-repo-128--a-project-administrators-remote-repository-takes-the-installations-outbound-path)).
- **When a change applies.** Every replica reads the table again on the change area `outbound_proxies` (within 2 s) and at least once a
  minute. A replica does not start without its first read, so it never sends a default's traffic directly for want of the table.

## The default deny list

`proxy.outbound.address_policy.deny_cidrs` has this default ([config/outbound.go](../../internal/config/outbound.go)):

| Range | What it is |
|---|---|
| `127.0.0.0/8`, `::1/128` | loopback |
| `0.0.0.0/8`, `::/128` | unspecified and "this network" |
| `::/96`, `2002::/16`, `2001::/32`, `::ffff:0:0:0/96` | IPv6 that carries an IPv4 address: the deprecated IPv4-compatible range, 6to4, Teredo, IPv4-translated |
| `169.254.0.0/16`, `fe80::/10` | link-local, including the instance metadata address `169.254.169.254` |
| `fd00:ec2::254/128` | the metadata address of one cloud |
| `100.100.100.200/32`, `168.63.129.16/32` | the metadata addresses of two other clouds |
| `224.0.0.0/4`, `ff00::/8` | multicast |
| `255.255.255.255/32` | broadcast |

The default list does **not** contain the private ranges `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` or the unique-local `fc00::/7`,
nor the shared address space `100.64.0.0/10`, in which some clusters place pods or services, nor the benchmarking range `198.18.0.0/15`.
An upstream that resolves to such an address is therefore reached by default, by every caller who may point a remote at it: a holder of
`repositories:write-config` or the Owner of any project. The exception is a remote of a format without package names (generic), which reads
any path a reader names: it reaches them only with `remote.privateAddresses`, which only a holder of `repositories:write-config` sets (rule 6).
That is recorded as
[H-6](../spec/repositories-and-proxy.md#h-6--remote-repositories-reach-private-networks); an egress `NetworkPolicy` would narrow it, and
the chart renders none ([H-516](#h-516--the-chart-restricts-no-egress-of-its-pods)).

`proxy.outbound.address_policy.allow_cidrs` (default empty) permits a range, and an allowed range wins over the deny list. Zoned
IPv6 addresses are refused before it is consulted, so an allow entry cannot open them.

## What is not covered by the check

- The object store and the backup target, by design ([H-56](../spec/architecture.md#h-56--the-object-store-endpoint-skips-the-egress-address-policy)).
- The OTLP span export ([H-53](../spec/operations-and-observability.md#h-53--span-export-bypasses-the-egress-address-policy)).
- The connection a proxy makes after Quader checked the target ([H-40](../spec/operations-and-observability.md#h-40--outbound-address-checks-are-weaker-through-an-outbound-proxy)).
- The private ranges, `100.64.0.0/10` and `198.18.0.0/15` for a remote of a format with package names, and `198.18.0.0/15` for every remote, which the default list does not deny ([H-6](../spec/repositories-and-proxy.md#h-6--remote-repositories-reach-private-networks)).
- The pod's other outbound paths: database, Valkey and Sentinel connections have their own addresses from configuration and are not
  checked by this policy. Their egress is the one of the pod network ([H-516](#h-516--the-chart-restricts-no-egress-of-its-pods)).

## Which hosts receive credentials

A remote repository's credential goes to the upstream origin and to the hosts of `extraHosts` entries with `sendCredentials: true`, and
to other origins of a redirect chain only with `forwardAuthOnRedirect` ([R-REPO-033](../spec/repositories-and-proxy.md),
[R-REPO-039](../spec/repositories-and-proxy.md), Q-ARCH-199). The rule is enforced in the client's round tripper, once per request and
per redirect hop ([hop.go](../../internal/outbound/hop.go), `CredentialPolicy`), not by the caller. The custom headers of R-REPO-036
travel with the credential, a sensitive value read from its sealed row on every request
([secret.go](../../internal/proxy/upstream/secret.go)). The client certificate of R-REPO-034 is decided per request and per hop as well, and
narrower: the policy as `ClientCertPolicy` must allow the hop, and the hop's host must match one of the hosts stored with the certificate
([Q-REPO-593](../spec/repositories-and-proxy.md#q-repo-593--a-client-certificate-stores-the-hosts-it-may-be-presented-to)). A client with a
certificate holds two transports, one whose handshake presents it and one whose handshake never does, and the round tripper sends each
hop through the transport of its decision (`certChoice` of [certificates.go](../../internal/outbound/certificates.go),
[Q-REPO-594](../spec/repositories-and-proxy.md#q-repo-594--a-request-that-must-not-present-the-certificate-goes-on-a-connection-pool-of-its-own)), so a
kept-alive connection never carries a request of the other decision:

| Request | Credentials and custom headers | Client certificate |
|---|---|---|
| to the origin (scheme, host and port equal) | sent | presented |
| to a host matching a `sendCredentials` pattern | sent | presented |
| redirect to any other origin, `forwardAuthOnRedirect: false` | removed | not presented |
| redirect to any other origin, `forwardAuthOnRedirect: true` | sent | presented |
| first request to any other host | removed, whatever the flag says | not presented |
| any hop that is not `https` while the origin is `https` | removed, whatever the rows above say | not presented |
| any hop to a host that matches none of the certificate's hosts | as the rows above | not presented, whatever the rows above say |
| the connection to an outbound proxy | none: the proxy's own `Proxy-Authorization` alone | not presented |

A remote whose upstream host matches none of its certificate's hosts is refused at save and in the unsaved upstream test
(`422 certificate_host_refused`), so the row on its hosts is met only by a redirect hop or an `extraHosts` host.

The row on a hop that is not `https` is checked first (`CredentialPolicy.allowed`, Q-ARCH-224): an `https` upstream's credential never travels in cleartext,
not to its own host over `http`, not to a `sendCredentials` host, not along a forwarded redirect. An `http` upstream is the operator's
choice of cleartext, and its hops keep the rows above. A credential read from a mounted file is narrower still: a row that says "sent"
to a host outside the file's domain folder fails the request with `502 upstream_secret_unavailable` and sends nothing
(`CredentialPolicy.Refuse`, [data-and-secret-flow.md](data-and-secret-flow.md#a-reference-goes-only-to-its-domain)).

`net/http` copies the headers of the first request to every redirect and strips only a few of them on a change of domain; the
policy removes `Authorization` and every credential or custom header it knows on every hop and sets them again only where the
table allows, so a header that is not one of the standard sensitive ones does not travel. The certificate is withheld by sending the
hop through the transport that has none ([roundtripper.go](../../internal/outbound/roundtripper.go)).
Pre-signed object-storage redirects therefore receive nothing by default.

A credential in a request's body is out of the policy's reach: no hop can strip a body, and `net/http` sends it again on a `307` or
`308` to whatever host the `Location` names. Such a request follows no redirect, and the redirect is its failed answer; for a header the
same requests already send the credential on the first hop only. Every outbound request with a credential in its body:

| Request | Credential in the body | Why it follows no redirect |
|---|---|---|
| A remote's exchange at a sign-on realm (Ansible's `authUrl`, [credential_exchange.go](../../internal/proxy/credential_exchange.go)) | the stored refresh token | marked [`outbound.WithCredentialInBody`](../../internal/outbound/hop.go), refused in the factory's `CheckRedirect` |
| The login's code exchange ([flow.go](../../internal/auth/oidc/flow.go) `exchange`) | the code, the PKCE verifier, the client secret with `client_secret_post` | the same mark |
| The image scanner's and the malware scanner's call | a scan token for one call | `outbound.LinkClient` follows no redirect |
| A Bastion's check call to the main installation | the token its caller presented | the interface client follows no redirect |

The token services of the other formats (a container registry's realm) are asked with a `GET`, the credential in a header, and their
redirects stay as above. The importer sends its credentials in headers only.

No write moves a stored sealed credential to another host or hands its use to another upstream: a change of `url`, a new
`sendCredentials` host, `forwardAuthOnRedirect` turned on or a change of `ansible.authUrl` needs the value again in the same write, whoever
writes, and so does a source key of a Terraform remote whose `url` or reachable hosts change
([Q-REPO-503](../spec/repositories-and-proxy.md#q-repo-503--every-writer-gives-an-upstream-secret-again-where-it-would-go-somewhere-new),
[data-and-secret-flow.md](data-and-secret-flow.md#upstream-credentials-of-remote-repositories)).

The advisory provider of an npm audit forward is reached through the same client and rows: a provider on the upstream origin, or on a
`sendCredentials` host, gets the credential, and one on any other host gets none
([data-and-secret-flow.md](data-and-secret-flow.md#the-audit-forward)).

## The well-known repositories: what an installation reaches by default

Built ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-066 to R-REPO-070; the image scanning's reading of
`scanner-trivy` is [vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-044's and built too). The built-in project
`upstream` holds a remote repository per upstream preset of the format catalog, every format but ClamAV having at least one (the preset IDs
are in [naming-conventions.md](../developer/naming-conventions.md#projects)), and `scanner-trivy` for Trivy's database. Grype's database
lies in `scanner-grype`, a generic local repository that connects nowhere: the task `vuln-sync-grype-db` fetches into it with the purpose
`vuln_source` above, only while the installation scans with Grype (R-VULN-057).

- **Nothing reaches out unasked.** Every preset repository is created off and stays off until an administrator switches it on; a new
  release's new registries arrive off. An off repository answers `404 repository_disabled` and opens no connection; the reconcile in
  `quader migrate` that creates them contacts no upstream. `scanner-trivy` connects only when the image scanning's job asks
  ([vulnerability-scanning.md](../spec/vulnerability-scanning.md)); no client request reaches it.
- **The same checks as every remote.** Their connections are of the purpose `remote`, under the address policy, the credential rows
  above and the redirect rules; an administrator's address override is validated as a remote's URL and passes the same policy at dial
  time ([H-1023](#h-1023--an-address-override-of-a-well-known-repository-moves-every-projects-traffic-to-a-host-of-the-administrators-choice)).
- **Who opens the door.** Only a holder of `repositories:write-config` switches one on; **Switch all on** opens every registry of the
  catalog at once, at `internal`, never `public`, but those whose provider attaches terms and the archives of old releases: each is
  switched on in its row, which says what it is. Which teams then cause traffic is their virtual repositories' choice, and the volume is
  bounded by the remote's ceilings, not by the switch ([usage-and-limits.md](../spec/usage-and-limits.md) R-LIM-015).

## The check for newer versions

On by default (the owner, 2026-12-25, [Q-OPS-2260](../spec/operations-and-observability.md#q-ops-2260--quader-reads-the-newest-released-version-from-its-public-chart-repository-once-a-day)):
a worker reads the public chart repository's index once a day, and the dashboard shows the newest released version
([check.go](../../internal/releasecheck/check.go), R-OPS-1080).

| | |
|---|---|
| Destination | `https://guided-traffic.github.io/quader/index.yaml`, or the mirror `system.release_index_url` names; an operator's address, not an administrator's |
| What is sent | One `GET` with `User-Agent: quader`: no version, no installation ID, no name. The host sees the address the request comes from and when. With tracing on and a propagator configured, the trace headers of every outbound request too |
| What comes back | Foreign text: at most 8 MiB, its YAML nodes counted before a tree is built, two fields of one chart's entries read by strict forms. No address in it is followed or shown, and nothing is installed |
| What a forged index can do | Show a wrong newest version. The release notes' link is made by Quader and leads to its own releases |
| Turn it off | `config.system.release_check: never`, **Settings › General › Check for newer versions** or Terraform's `quader_release_check` (`settings:write`, audited as `system.release_check_changed`) |

## The contact address for registries that ask

Empty by default. Some registries ask every client for an address their operators can write to; an administrator sets one for the
installation ([R-REPO-11280](../spec/repositories-and-proxy.md#r-repo-11280--the-installations-contact-address-for-registries-that-ask-for-one),
`Clients.contact` of [clients.go](../../internal/proxy/upstream/clients.go)).

| | |
|---|---|
| Destination | The hosts of a registry whose provider asks, over `https` alone. Today Packagist: `repo.packagist.org` and `packagist.org`. No archive host, no redirect's target elsewhere, no other upstream |
| What is sent | `User-Agent: quader/<version> (mailto=<address>)` with every request, of a team's own remote of the registry too |
| Who sees it | The registry's operators and whoever serves and logs for them, for as long as they keep it: use a shared mailbox, not a person's. In Quader, holders of `settings:read` and readers of the audit log |
| What an entry can do | Nothing to the header: only a plain e-mail address is stored, and one without that form is not sent (`ValidContactAddress` of [upstream_contact.go](../../internal/sysstate/upstream_contact.go)) |
| A restored copy | An installation restored from a backup sends the address too |
| Turn it off | Empty the field in **Settings › General › Contact address for public registries** (`settings:write`, audited as `system.upstream_contact_changed`) |

## Requests of the upstream catalogue

Built ([remote-curation.md](remote-curation.md)): the catalogue of a remote reaches the upstream, its `extraHosts` and the
catalogue hosts its preset declares (`hub.docker.com`, `gitlab.com`, npm's replication host, `ollama.com`); a person names no host. Every request passes
the address policy at connect time like the remote's own, through the same lent upstream as a mirror's discovery below. A bulk
download's expansion reaches the same hosts; the fetch of its rows does not (Q-CUR-167).

A catalogue host is read for a person alone: Ollama's `ollama.com/<name>/tags` at a person's lookup or preview, never by a run, a
check of a request or the shadowing probe of a first push
([ADR-816](../decisions.md#adr-816--the-format-contract-loses-the-list-page-ollamacom-is-read-at-a-persons-lookup-alone)).

## Requests of a mirror's discovery

A remote repository in mode `mirror` discovers the packages of its upstream through requests that the format's lister names
([R-REPO-051](../spec/repositories-and-proxy.md), [Q-REPO-151](../spec/repositories-and-proxy.md#q-repo-151--a-discovery-request-reaches-the-upstream-the-extrahosts-entries-and-the-hosts-the-lister-names-and-the-last-never-get-a-credential)).
The lister sends none itself: every request goes through `Upstream.Get`, which is [Engine.Get](../../internal/proxy/get.go) behind the
host of [internal/formathost/mirror_host.go](../../internal/formathost/mirror_host.go). Besides the rules of the client above it
applies these:

| Request | Allowed host | Credentials, custom headers, client certificate |
|---|---|---|
| to the upstream origin | yes | as for a client: the credential and custom headers sent, the client certificate presented |
| to a host of `extraHosts` | yes | as for a client: sent only with `sendCredentials` |
| to a host the lister names for this upstream (`MirrorHosts`, for example npm's replication host of the public registry), or a catalogue host of the preset | yes, by host name, and never over `http` while the upstream is `https`; a redirect only to the same host name | **never**: not even when an `extraHosts` entry with `sendCredentials` matches the host |
| to any other host | no: `502 foreign_host_denied`, nothing is sent | n/a |

The check of the host is [Client.AllowedMirror](../../internal/proxy/upstream/client.go), before the request takes its slot. The
refusal of the credential for a discovery host is a mark on the request's context
([outbound.WithoutCredentials](../../internal/outbound/hop.go)): the credential policy removes the credential and the custom headers, and withholds the client certificate at the handshake, on every
hop of a marked request, so a redirect from the
discovery host keeps the mark. A second mark ([outbound.WithSameHostRedirects](../../internal/outbound/hop.go)) refuses a redirect to
another host name before it is sent (`502 foreign_host_denied`): the host was checked, its redirect target would not be. A format
sets the `Accept` header and nothing else (`Upstream.Get` takes no other header), and the policy removes any `Authorization` header on
every hop, as for every request of a remote.

The other rules of a background request, which are security relevant because they decide what a pass can do to clients: its outcomes
never move or reset the circuit that turns clients away ([R-REPO-054](../spec/repositories-and-proxy.md)), so an upstream that
throttles the pass cannot make clients see `upstream_assumed_offline` or `upstream_pause`; the populate event of what it stores names the system as actor
and `mirror` as reason ([R-REPO-057](../spec/repositories-and-proxy.md)); and the body of a request that names no bound is read up to
32 MiB ([Q-REPO-152](../spec/repositories-and-proxy.md#q-repo-152--the-body-of-a-discovery-request-that-names-no-bound-is-read-up-to-32-mib)).

## The upstream test

`POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream-test` and `POST /api/v1/projects/{projectKey}/upstream-tests` send one
request, for a registry's challenge one login at its token service, and for a format that verifies its upstream (apk, RPM, Debian) the signature
beside the probe and, for RPM without upstream keys, the key file beside it, each read up to 64 KiB
([Q-REPO-678](../spec/repositories-and-proxy.md#q-repo-678--the-stage-signature-asks-the-key-file-beside-the-signature-and-may-offer-its-key)), through a remote repository's client
([proxy/upstream/probe.go](../../internal/proxy/upstream/probe.go)), as a connection test in stages ([The connection tests](#the-connection-tests)).
The client is the one real fetches use, so the address check, the trust store, the source network, the redirect limit and the credential
policy apply unchanged; a refusal fails the stage Address with the reason `egress_denied`, the address and the rule, and counts in
`quader_outbound_egress_denied_total{kind="remote"}`. The
operation needs `repositories:write-config`, or the Owner role in the project the path names; the saved test reads the repository by
its project and key, so an Owner tests only the repositories of its project. The unsaved test of an Owner without the capability takes no
`secretRef`, no `sourceNetwork`, no `outboundProxy.mode` but `default` and no `privateAddresses` but `false` (Q-REPO-127, [Q-REPO-128](../spec/repositories-and-proxy.md#q-repo-128--a-project-administrators-remote-repository-takes-the-installations-outbound-path)),
so it reaches the network through the installation's path and sends no secret of the installation. A repository in offline mode, and every
repository while the global offline mode is on (`proxy.global_offline` or the runtime switch, R-REPO-031), is not contacted. `Client.Allowed` ([client.go](../../internal/proxy/upstream/client.go)) refuses a URL taken from upstream metadata whose host is
neither the upstream's nor in `extraHosts` (`502 foreign_host_denied`), and one that leaves an `https` upstream for `http` (`502
insecure_redirect`, as a redirect to `http` is refused), before any address is resolved (Q-ARCH-224).

## Addresses that come from upstream documents

The engine builds the upstream URL of a fetch from three sources, and each passes `Client.Allowed` ([proxy/fetch.go](../../internal/proxy/fetch.go),
`request`) before a request is sent: the repository's URL and the canonical path; the URL map (`remote_url_map`), which names the URL a document
recorded for a path of its own package, for an artifact and for a metadata path alike (R-REPO-043); and, for a format whose addressing follows a
discovery document, the addresses that document names (the format's adapter reads them from the parsed document the engine hands it,
Q-ARCH-268). No client path chooses a host. A Helm remote asks the recorded address of a provenance file after the index dropped its
version, while it holds the version's archive; `Client.Allowed` decides by the settings of that moment (Q-HELM-15280). A discovery document is a cache entry like any other: a caller who may not fill the cache never causes
its fetch, and a probe of the shadowing check resolves it as the system, so a first publish can cause one request to the upstream's discovery
document and store it. The probe and the fetches of a copy that runs as a job leave from the `worker`, under the same rules and the same
upstream clients ([Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)); none leaves from `api`, which hands
such a copy, move or restore to the job ([Q-ARCH-33160](../spec/architecture.md#q-arch-33160--what-api-would-have-to-ask-an-upstream-for-becomes-its-job)).

## The connection tests

A connection test of R-UI-288 ([conntest.go](../../internal/outbound/conntest.go), [probe.go](../../internal/outbound/probe.go)) measures
its stages on the client of the test's purpose, never on a second path: the address policy, the proxy selector, the trust store and the
client certificate are the ones its real requests meet. Each test takes a fresh connection pool of that client, so a stage is measured on a
connection the test opened, not one a request before it left open; the pool is closed when the test ends. A format's stage that asks a
host beside the upstream's, as RubyGems' and Conda's `index` do, is held to the host rule of the repository's fetches before anything is sent
([Q-ARCH-33800](../spec/architecture.md#q-arch-33800--a-formats-own-stage-of-the-upstream-test-asks-a-host-beside-the-upstreams)). The facts name what the client
saw: each resolved address with the policy's verdict, the proxy taken (its host, never its user information), the address that answered,
the certificate's names, issuer and end and the trust store that verified it (`system`, the CA file of `proxy.outbound.tls.ca_files`, or a
CI issuer's own `caBundleRef`, named as it is set).

A failed stage carries its last exchange: the method, the URL without user information and scrubbed as the request log scrubs it, the
status, the answer's head and the first KiB of its body, of an answer that is no text the head alone
([Q-UI-142850](../spec/api-and-ui.md#q-ui-142850--an-answer-that-is-no-text-is-named-as-binary)). The value of `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie` and of
every header whose name holds `token`, `secret`, `key`, `password`, `session` or `auth` (but `WWW-Authenticate` and
`Proxy-Authenticate`) is `[redacted]`, and every value the test was handed with `WithSecrets` (the assistant's key; a remote's credential, its header value, its token or Base64
part and a Basic password, each also query-escaped, path-escaped and in Base64-URL, `encodedForms` of
[probe_body.go](../../internal/proxy/upstream/probe_body.go)) is replaced in the
URL, the head, the body and the error's sentence; a form not on that list is [H-2000](data-and-secret-flow.md#h-2000--a-credential-an-upstream-returns-in-a-form-not-foreseen-is-shown).
A body cut at the 1 KiB mark that ends in the start of such a value loses that start. The `200` of a token service, which holds the token,
shows its head only. An address the server handed back can be a credential itself (a signed download), issued to an account whose secret
the caller may not read ([Q-OPS-1230](../spec/operations-and-observability.md#q-ops-1230--a-failed-stage-shows-a-handed-back-address-without-the-values-of-its-query)):

| Where a failed stage could show it | What it shows |
|---|---|
| `Location`, `Content-Location` | host, path and the names of the query, every value `[REDACTED]`; `[redacted]` for text that is no address |
| `WWW-Authenticate`, `Proxy-Authenticate` | as sent: a challenge holds no credential |
| every other header, the body, the error's sentence | the text after the installation's scrubber ([R-OPS-013](../spec/operations-and-observability.md#r-ops-013--secret-redaction)) |
| the body of a redirect | nothing: it repeats the target |

```mermaid
flowchart LR
  T[ConnectionTest] -- fresh pool --> C[client of the purpose]
  C --> P{address policy}
  P -- refused --> F[stage Address failed]
  P -- allowed --> X[proxy selector] --> D[dialer: DNS, TCP] --> S[TLS: trust store, client certificate]
  S --> R[request] --> E[exchange: head and 1 KiB, redacted]
```

Built: the assistant's test (`POST /api/v1/settings/agent/test`, `settings:write`), the upstream tests of [The upstream test](#the-upstream-test)
and the CI issuer's test (`POST /api/v1/ci/issuers:test`, `ci:write`, [issuers_test_connection.go](../../internal/ci/issuers_test_connection.go)).
The issuer's test is the one place where bytes of an issuer's answer leave the server: a key fetch's `last_error` and its audit event hold
none (R-CI-003), the test's failed stage shows the first KiB to its caller and stores nothing of it
([Q-CI-146](../spec/ci-federation.md#q-ci-146--discovery-and-keys-check-what-a-creates-fetch-checks-and-a-failed-one-shows-what-it-read)).

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-446](../spec/bastion.md#h-446--the-connection-to-the-main-installation-is-not-under-the-egress-address-policy): a Bastion's connection to its main installation is not under the egress address policy.
- [H-6](../spec/repositories-and-proxy.md#h-6--remote-repositories-reach-private-networks): remote repositories reach private networks.
- [H-40](../spec/operations-and-observability.md#h-40--outbound-address-checks-are-weaker-through-an-outbound-proxy): outbound address checks are weaker through an outbound proxy.
- [H-53](../spec/operations-and-observability.md#h-53--span-export-bypasses-the-egress-address-policy): the span export bypasses the egress address policy.
- [H-56](../spec/architecture.md#h-56--the-object-store-endpoint-skips-the-egress-address-policy): the object-store endpoint, and with it the backup target, skips the egress address policy.
- [H-971](#h-971--the-upstream-test-tells-its-caller-whether-a-credential-is-accepted-from-quaders-address): the upstream test tells its caller whether a credential is accepted, from Quader's address.
- [H-3534](#h-3534--a-password-to-an-http-proxy-crosses-the-network-in-clear): a password to an `http://` proxy crosses the network in clear.
- [H-3535](#h-3535--a-replica-uses-the-proxies-it-read-until-the-change-reaches-it): a replica uses the proxies it read until the change reaches it.
- [H-3924](#h-3924--a-connection-test-tells-an-administrator-what-it-sees-of-an-address): a connection test tells an administrator what it sees of an address.
- [H-2000](data-and-secret-flow.md#h-2000--a-credential-an-upstream-returns-in-a-form-not-foreseen-is-shown): a connection test's exchange hides a secret only in the forms it knows.

### H-1023 · An address override of a well-known repository moves every project's traffic to a host of the administrator's choice

Stage: `setUpstreamRepositoryAddress` ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-069, built).
Subject: the requests of every team whose virtual repository lists the repository, and the content they receive.

- **Live by design, the owner's escape hatch** ("für solche Fälle …, wo wir eine solche Anpassung übersehen haben
  und wir nicht schnell genug einen Patch bereitstellen"). One administrator's write makes every project's misses for that registry go to
  another host, which then decides what every team installs. The address policy keeps it off denied ranges, the account stays only with
  its hosts, the write needs recent authentication and is audited, and the admin page marks the repository **Differs from Quader's**;
  nothing tells the teams, and nothing compares what the new host serves with the public registry (an integrity check against the
  upstream's own digests still applies where the format has one, R-REPO-041).
- A remote repository of a project asks a session for the same recent sign-in when its url moves or a host is added
  ([Q-AUTHZ-1300](../spec/authorization.md#q-authz-1300--a-repository-write-that-widens-asks-for-a-recent-sign-in-inside-the-write)).
- What makes it real: a compromised administrator session or a mistyped host. Reset it to the product's address
  (`resetUpstreamRepositoryAddress`); the audit filter `repository.updated` with `remote.url` finds every override.

### H-1024 · A release moves the well-known repositories' traffic without an administrator's act

Stage: the reconcile of `quader migrate` ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-067, built). Subject: the hosts the installation contacts for the registries an administrator switched on.

- **Live by design.** A new release that changes a preset's address or hosts changes them in every installation
  that upgrades, for every repository whose address no administrator overrode; the change is in the release's code and in an audit
  event with the actor `system:catalog`, and a stored account is removed rather than sent to the new hosts (Q-REPO-377). An
  installation trusts its releases' choice of registry hosts as it trusts their code.
- What makes it real: a release with a wrong or hijacked registry host. An administrator's override keeps the old address until it is
  reset.

### H-282 · The upstream test tells its caller what it sees of an address

Stage: the stages of the upstream test ([proxy/upstream/probe.go](../../internal/proxy/upstream/probe.go), `ConnectionTestResult`), which a
holder of `repositories:write-config` and the Owner of any project run (`testRepositoryUpstream`, `testUpstream` in
[openapi.yaml](../../api/openapi.yaml)), for a saved and for an unsaved configuration.

Live: the address check refuses the denied ranges, but the private ranges are reachable by default
([H-6](../spec/repositories-and-proxy.md#h-6--remote-repositories-reach-private-networks)). For a URL the caller names, the stages report
the resolved addresses and the address policy's verdict on each, the address that answered, the certificate's names, issuer and end, the
HTTP status and the server's `Server` header, each stage's duration and a reason that tells a refused connection from a timeout and an
unknown name. Subject: hosts and ports of the internal networks that the pods can reach, probed one request at a time by a principal who may
already configure a remote repository: an administrator of repositories, or an Owner, who creates remotes in the project (Q-AUTHZ-173). The
address rules are the same for both, checked at connect time. An installation that does not want this narrows the allow list or names few
Owners.

What makes it real: such a caller and an installation whose cluster restricts no egress of Quader's pods
([H-516](#h-516--the-chart-restricts-no-egress-of-its-pods)). The body of
a passed test is never returned, at most 64 KiB are read, and the messages never repeat the URL's query; the status and the timing are the
channel, and since [Q-REPO-489](../spec/repositories-and-proxy.md#q-repo-489--the-upstream-tests-answer-names-what-it-asked-and-what-came-back)
(2026-11-25) the text of an answer too: since [Q-REPO-628](../spec/repositories-and-proxy.md#q-repo-628--the-upstream-tests-answer-is-its-stages)
(package CT-2) a failed stage carries its answer's head and first KiB, for an error status and for a `200` the format's hint refuses, so
an internal service's error page (a stack trace, a version, an internal host name) or the start of a page that is no registry's is read
by the test's caller. What
the cache never returns, the test now does for an error status; the caller could point a repository at the same address and read its
successful answers through the cache before ([H-6](../spec/repositories-and-proxy.md#h-6--remote-repositories-reach-private-networks)).
Since [ADR-329](../decisions.md#adr-329--the-upstream-test-asks-the-format-what-the-probes-answer-says-of-the-address) the format reads a
successful answer's body too, and its `hint` says whether the answer has the shape the format's clients read there (a web page, an API
root, a service index and which required resource it lacks): a fixed sentence per case, never a byte of the body.

### H-971 · The upstream test tells its caller whether a credential is accepted, from Quader's address

Stage: the upstream tests of [R-REPO-024](../spec/repositories-and-proxy.md#r-repo-024--remote-repository-settings) and
[R-REPO-064](../spec/repositories-and-proxy.md#r-repo-064--the-upstream-test-follows-a-token-handshake-and-names-the-token-service)
([repository/upstream.go](../../internal/repository/upstream.go)).

Subject: the accounts of an upstream registry and of its token service. A holder of `repositories:write-config`, or the Owner of a
project, can send a typed credential to a registry, or to its token service (`tokenLogin` in
[probe.go](../../internal/proxy/upstream/probe.go)), and read whether the stage Credential passes; the registry sees Quader's egress address, not the
caller's, so its per-address limits and blocks fall on Quader. Live for upstreams that answer the probe. Narrowed: each principal has
a budget of 60 tests, refilled at 60 an hour (the limiter `api.upstream_tests`, `429` above it), so a guess runs at about one credential
a minute instead of the write class's 10 a second. What is left: that rate per principal, and the caller must already be able to
configure a repository; the test is in the request log ([R-OPS-010](../spec/operations-and-observability.md#r-ops-010--request-log)),
not an audit event.

### H-516 · The chart restricts no egress of its pods

Stage: the pod network of every pod the chart deploys (the serving Deployments, the migration Job, the backup and restore
pods); the chart's policies are ingress rules only
([networkpolicy.yaml](../../deploy/helm/quader/templates/networkpolicy.yaml)), by the owner's rule of 2026-11-04
([ADR-154](../decisions.md#adr-154--network-policies-are-ingress-rules-between-the-charts-pods-each-with-its-port)).

Live for every installation whose cluster operator adds no egress policy of their own. Subject: every address the pod
network reaches from a Quader pod, the cloud metadata endpoints (`169.254.169.254`) and in-cluster services among them,
reached by a process that is no longer Quader's own code, or by a connection the address check does not cover: the object
store ([H-56](../spec/architecture.md#h-56--the-object-store-endpoint-skips-the-egress-address-policy)), the span export
([H-53](../spec/operations-and-observability.md#h-53--span-export-bypasses-the-egress-address-policy)), and the database,
Valkey and Sentinel connections, whose addresses come from configuration.

What remains is the address policy of this page, which every outbound client that Quader builds applies at connect time in
every role, and the cluster operator's own policy. The second layer an egress policy of the chart would have added was weighed
and dropped with the owner's rule; R-HA-042 lists what each role must reach for an operator who writes one.

What makes it real: a flaw that lets an attacker run code in a Quader process or steer a connection outside the outbound
clients of `internal/outbound`, in a cluster without an egress policy.

The chart `quader-bastion` follows the same rule since the owner's decision of 2026-11-05; the gap of its pods, which are built
to face the internet, is [H-522](bastion.md#h-522--the-chart-restricts-no-egress-of-the-bastion-pods). The `scanner` pods, which hold
no credential but run the analyser on hostile images, need DNS and the scan listener of `packages` only; their gap is
[H-1036](image-scanning.md#h-1036--the-chart-restricts-no-egress-of-the-scanner).


### H-524 · A discovery host learns what a mirror asks it

Stage: the requests of a mirror's pass to a host the format's lister names ([Client.AllowedMirror](../../internal/proxy/upstream/client.go);
[Requests of a mirror's discovery](#requests-of-a-mirrors-discovery)).

Live for every mirror of an upstream whose lister names such a host: npm's replication host `replicate.npmjs.com`, for a mirror whose
`remote.url` is the public registry (the lister is built). The request carries no credential, no custom header and no client certificate, but it carries the path and query, the
`Accept` header, Quader's `User-Agent` and the source address of the pod. Subject: the discovery host sees which key ranges and
change sequences the mirror reads and when, so it learns that this installation mirrors the upstream, the include patterns' literal
prefixes (a lister narrows its ranges by them) and the pace of the passes.

What makes it real: an operator of the discovery host who correlates source addresses with an installation. The names a mirror asks
for are names of the public upstream. The include patterns' literal prefixes are the exception: the replication host receives each as
`startkey` and `endkey`, so a prefix that is an internal scope or package name (`@acme/*` of a company that publishes `@acme/*` privately) tells
it that the name exists in that organisation's configuration, though not whether any package is published. The mirror never sends the
names of the installation's own packages (the engine's held names are not asked of the replication host), and a mirror of any other
upstream sends nothing to it.

### H-3534 · A password to an `http://` proxy crosses the network in clear

Stage: a named proxy with an `http://` URL and a password ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-037).
Subject: the proxy's credential, and for an `http://` target the whole request, on the path between the pod and the proxy.

- **Live** for every such proxy: `Proxy-Authorization: Basic` is base64, not encryption, and travels on the plain TCP connection to the
  proxy, as every client that speaks to an HTTP proxy sends it. An `https` target's own traffic stays inside the tunnel's TLS. A sealed
  password does not get there by a change of the address alone: `https` to `http` asks for it again (Q-REPO-572).
- What makes it real: an observer on the pod network or between the cluster and the proxy. What ends it: an `https://` proxy URL, which
  Quader supports (the connection to the proxy is TLS, verified against the installation's trust), or a proxy without a password that
  admits the pods by address.

### H-3535 · A replica uses the proxies it read until the change reaches it

Stage: the snapshot of [snapshot.go](../../internal/outboundproxies/snapshot.go). Subject: the requests a replica sends between a write
and its next read of the table.

- **Live by design.** A deleted proxy, a removed default or a new password is used by a replica until the change area reaches it, within
  2 s; a lost change is read at the latest after a minute. A replica that cannot read the database keeps its last snapshot for as long as
  it cannot, and logs each failed read.
- What makes it real: an administrator who removes a proxy because it is compromised; requests in that window still go through it.
  Proxy-side: revoke the account on the proxy itself, which ends it at once.

### H-3924 · A connection test tells an administrator what it sees of an address

Stage: the assistant's endpoint test (`TestEndpoint` of [endpointcheck.go](../../internal/agent/endpointcheck.go), `settings:write`) and
the CI issuer's test (`Service.Test` of [issuers_test_connection.go](../../internal/ci/issuers_test_connection.go), `ci:write`) on the
stages of [conntest.go](../../internal/outbound/conntest.go). Subject: hosts and ports the pods can reach, read through the client of the
purpose `agent_model`, and over https only through `oidc_discovery` and `jwks`.

- **Live** for a holder of `settings:write` (of the system roles `admin` only): for a URL the caller types, the result names the
  resolved addresses and the address policy's verdict on each, whether the port refused or did not answer, the certificate's names,
  issuer and end, and for a failed stage the answer's head and its first KiB. The same caller could point the assistant at the address
  and read a turn's error, so the test adds the detail, not the reach; the address policy still refuses its denied ranges, and the
  test's stage Address fails for plain http to a host that is no loopback before anything is sent.
- **Live** for a holder of `ci:write` (the system roles `admin` and `security-admin`) in the same way, for an https URL: the issuer URL, its
  `discoveryUrl` and the `jwks_uri` a document names. A create with `validate` fetched the same addresses before and named only a class
  and a host; the test adds the first KiB of a failed stage's answer (Q-CI-146).
- Narrowed: both tests are on the per-user budget of the upstream tests (`api.upstream_tests`, 60 an hour); the request log records them.
  What makes it real: an installation whose cluster restricts no egress of its pods ([H-516](#h-516--the-chart-restricts-no-egress-of-its-pods)).
  The upstream tests have the same form since CT-2; their own gap is [H-282](#h-282--the-upstream-test-tells-its-caller-what-it-sees-of-an-address).

### H-5190 · The contact address is not confirmed

Stage: the setting `putUpstreamContact` ([upstream_contact.go](../../internal/sysstate/upstream_contact.go)). Subject: a holder of
`settings:write`.

- **Live** once an address is set: Quader checks its form and sends no mail, so a mistyped address, or somebody else's, is sent as it is, and
  nothing in Quader shows it.
- What makes it real: a registry's operators who write to it. They reach nobody, or the wrong person, and the installation learns nothing of
  the problem. The setting and the event `system.upstream_contact_changed` name the address and who set it.
