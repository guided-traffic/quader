# Security review · sweep 14: A stored secret is kept when a write changes who receives it or who directs its use

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

Sealed secrets can be kept across an update (`{"set": true}`, a patch that leaves the member out) by a writer who cannot read
them. The rule (Q-REPO-503) is that a kept credential is asked for again when the place it goes to changes. The mistake: the
'did the target change' test is narrower than the ways the target can change. Found: only the hostname is compared, so scheme
(https to http) and port may change (outbound proxy password, assistant key); for source keys only widened host lists count,
although the upstream URL decides which repository, bucket or object the key fetches (`remote.sources` SSH, S3 and GCS keys:
`case FieldSourcesGCSKey: return false`); a host pattern with `sendCredentials` may be `*` or `*.tld`, so the 'place' is every
host an upstream names; a client certificate is offered to the proxy's handshake as well as the target's. A project Owner on the
delegated path (`checkDelegatedRemote`) is the usual writer. The correct sibling compares scheme, host and port
(`internal/outbound/hop.go:164`, `internal/proxy/authenticator.go:260`, `internal/importer/client.go:274`,
`internal/formats/ollama/remotekey.go:138`) and treats any change of `remote.url` as a move for the password and sensitive
headers (`credentialHostsWiden`); `ref.BindsPattern` binds a `secretRef` to a domain.

First seen in: [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027),
[SR-126](module-09-outbound-proxy-mirror-virtual.md#sr-126), [SR-127](module-09-outbound-proxy-mirror-virtual.md#sr-127),
[SR-138](module-10-stored-content-and-file-serving.md#sr-138),
[SR-158](module-13-backup-import-configuration-logging-cli.md#sr-158),
[SR-275](module-09-outbound-proxy-mirror-virtual.md#sr-275), [SR-297](module-15-ci-federation-assistant-docs-search.md#sr-297).

What the reviewer says it read: About 45 sibling places listed (every sealed secret column with a keep path, every host compare
that decides where a credential goes, every connection test and side endpoint), about 38 read (34 found sound, 4 with a finding)
and 7 not covered; all static reading, nothing run.

## Findings

2 Low · 2 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-257](#sr-257) | Low | Confirmed | The address operation of a well-known repository keeps the account with `{"set": true}` while the address moves |
| [SR-258](#sr-258) | Low | Confirmed | A mounted secret (`secretRef`) is bound to its domain, not to https or a port |
| [SR-328](#sr-328) | Info | Confirmed | An Ollama remote's own key keeps signing for whatever upstream a write names |
| [SR-329](#sr-329) | Info | Confirmed | A kept credential passes the move check when the stored `remote` section does not load |

<a id="sr-257"></a>

### SR-257: The address operation of a well-known repository keeps the account with `{"set": true}` while the address moves

- **Severity / CWE:** Low / CWE-441 (unintended proxy or intermediary), CWE-522
- **Status:** Confirmed by reading the whole path from the handler to the sealed row. Not run. Not verified: no test
  was executed, and whether the web UI ever sends this body (the page asks for the account again in its own
  dialog).
- **Fixed:** 2026-12-24, by the change "a well-known repository's stored password is no longer sent to a new upstream address"
  (package SRF-KEEP-1; R-REPO-069, Q-REPO-741). An address that would send the account to other hosts is refused with
  `secret_value_required` until the password is typed again or removed. The operation's refusals about the account answer that
  documented code now, no longer `validation_failed`.
- **Module:** Sweep: A stored secret is kept when a write changes who receives it or who directs its use
- **Location:**
  - `internal/api/v1/upstream_repositories_api.go:474-481` (`SetUpstreamRepositoryAddress`): `account` present sets
    `AccountSet`; `password` is passed on as raw JSON.
  - `internal/repository/upstream_ops.go:881-894` (`writeAddress`): the refusal of a moved address holds only for
    `!accountSet`.
  - `internal/repository/upstream_ops.go:1029-1041` (`valueOnly`): refuses a `secretRef` only.
  - `internal/repository/upstream_ops.go:984-997` (`setAccount`): writes the raw `password` member into the document.
  - `internal/repository/upstream_ops.go:447-452` (`upstreamWrite`) with `upstream_store.go:44-47` (`productCaller`).
  - `internal/repository/delegated.go:43-46` (`remoteWriteRules`): returns before `checkKeptCredential` for a write
    of the product by a caller who is not restricted.
  - `internal/repository/validate_remote.go:341-343` (`credentials`): `{"set": true}` becomes `secretKeep`.
  - `internal/repository/secrets_store.go:173-186` (`writeSecrets`): `secretKeep` asks only that a sealed row exists.
- **Description:** `PUT /api/v1/upstream-repositories/{key}/address` promises that a stored account stays only while
  the hosts that receive it stay, "for every caller" (comment of `SetUpstreamAddress`, `api/openapi.yaml:21078-21081`:
  "unless the body carries `account`, a new one or `null`"). `writeAddress` takes the mere presence of `account` as
  the new entry. It never looks at the form of `account.password`: `valueOnly` refuses a reference, nothing refuses
  the keep marker. The marker reaches the document's validation, which turns it into `secretKeep`. The one rule that
  refuses a kept value whose hosts move (`checkKeptCredential`, Q-REPO-503) is skipped, because the operation writes
  as the product (`c.product.on`). `writeSecrets` then keeps the sealed password. The account of the old address is
  now the account of the new one, and the next fetch sends it there. An ordinary remote refuses the same write for
  an administrator (`docs/spec/repositories-and-proxy.md:4313`, `:4404`).
- **Trigger condition:** a well-known repository with a stored (not declared) account; a caller with
  `repositories:write-config` on the project `upstream` and a recent authentication sends the address operation with
  a `url` of another origin (or a new `extraHosts` entry with `sendCredentials`) and an `account` whose `password`
  is the keep marker a read shows. The caller needs no knowledge of the password.
- **Impact:** an administrator who cannot read the stored account (it was typed by another administrator; a read
  shows only `{"set": true}`) makes Quader send it to a host of their choice: the token of the organisation's
  Docker Hub, GitHub or Hugging Face account. The write is audited (`repository.updated`, the secret as a
  fingerprint, which does not change) and asks for a recent authentication; the actor is an instance-level
  administrator, hence Low. The spec's rule and the operation's own comment say it must not pass.
- **Fix recommendation:** in `writeAddress`, when `accountSet && account != nil` and the credential hosts of the
  stored and the wanted address differ, require `account.password` to hold `value` (or be absent with `authMode`
  `none`); answer 422 `secret_value_required` at `/account/password` otherwise. More robust: do not exempt product
  writes that carry a caller's body from `checkKeptCredential` (pass the moves to `remoteWriteRules` for the address
  operation), so the rule lives in one place. `SetUpstreamAccount` alone moves nothing and may keep the marker.
- **Regression test:** `internal/repository`, a unit test beside `upstream_accounts_test.go`: a well-known remote
  with a sealed account, `SetUpstreamAddress` with another origin and `Account.Password` = the keep marker, expect
  422 `secret_value_required` at `/account/password`; the same body with the stored origin is accepted. In process,
  milliseconds, no data.
- **Dependencies:** same class as [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027),
  [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027),
  [SR-127](module-09-outbound-proxy-mirror-virtual.md#sr-127),
  [SR-297](module-15-ci-federation-assistant-docs-search.md#sr-297). A bare wildcard in the new
  `extraHosts` widens it: [SR-126](module-09-outbound-proxy-mirror-virtual.md#sr-126). Unrelated to the others:
  [SR-275](module-09-outbound-proxy-mirror-virtual.md#sr-275),
  [SR-158](module-13-backup-import-configuration-logging-cli.md#sr-158),
  [SR-138](module-10-stored-content-and-file-serving.md#sr-138).

<a id="sr-258"></a>

### SR-258: A mounted secret (`secretRef`) is bound to its domain, not to https or a port

- **Severity / CWE:** Low / CWE-319 (cleartext transmission), CWE-441
- **Status:** Confirmed by reading: the binding compares host names only at the save, at the unsaved test and at the
  hop, and a remote's `url` may be `http://`. Not run. Not verified: whether an installation's egress rules
  (`R-REPO-038`) would stop the plain-http hop in a given deployment.
- **Fixed:** 2026-12-25, by the change "a secret the operator mounted from a file is no longer sent in clear text, a remote
  repository that uses one must speak https" (package SRL-SECRETREF-1; R-REPO-033, R-OPS-029, Q-REPO-810). A reference on an
  `http` upstream is refused at the save with `422`, and a request that would carry the secret over plain http is not sent
  (`502`); plain http to a loopback address stays possible. Unit tests hold it. What stays is H-5034: the folder binds the
  domain and not a port.
- **Module:** Sweep: A stored secret is kept when a write changes who receives it or who directs its use
- **Location:**
  - `internal/repository/secret_ref.go:51-62` (`SecretRef.BindsHost`): host name, "without port", no scheme.
  - `internal/repository/validate_remote.go:351-362` (`remoteResolver.bound`), `:206-208` (`url`: `http` is accepted
    with the warning `plain_http_upstream`).
  - `internal/proxy/upstream/secret.go:96-125` (`credential.binding`), `internal/outbound/hop.go` (`Bound` and the
    https rule, which does not hold when the origin itself is `http`).
  - `internal/proxy/upstream/clients.go:328`, `:336`, `:493` (`newRefSecret`; `ephemeral` resolves a reference for
    the unsaved test).
  - Same binding: `internal/outboundproxies/proxies.go:205`, `:214`, `internal/outboundproxies/snapshot.go:225`,
    `internal/agent/settings.go:376`, `:420`, `:656`.
- **Description:** a holder of `repositories:write-config` cannot read a mounted file, but directs its use by naming
  it. Q-REPO-493 binds the file to the domain of its folder, and that part is sound. The binding has no scheme and no
  port. The same writer therefore may name the file on a remote whose `url` is `http://<domain>/` or
  `https://<domain>:<other port>/`, in a save or in the unsaved upstream test, and the value is sent there. A sealed
  value has the stronger rule: any change of `url` asks for it again (`credentialHostsWiden`). A reference is
  exempt from that rule by design ("A reference stays bound to its domain instead", spec line 4324), so the domain
  binding is all that holds for it. The outbound proxy's password (an `http://` proxy takes it in clear, H-3534) and
  the assistant's key (https or loopback only, port free) share the binding.
- **Trigger condition:** an operator mounted a secret under `<domain>/`; a writer with `repositories:write-config`
  on any project creates or changes a remote, or runs the unsaved test, with the reference and an `http` URL or
  another port of a host under that domain.
- **Impact:** the secret crosses the network in clear text where an attacker on the path reads it, or goes to another
  service on the same host (a shared host with a user-run service on a high port). The writer gains nothing directly;
  it needs a second position (on the path, or on that port). Low.
- **Fix recommendation:** refuse a reference on a URL that is not `https` (at the save, at the unsaved test and in
  `credential.binding`), as `CredentialPolicy` already refuses a credential on a plain-http hop of an https origin.
  For the port, either accept the residue in Q-REPO-493 in so many words, or let a folder name carry an optional
  port (`<domain>:<port>/`) and bind to the default port otherwise.
- **Regression test:** `internal/repository`, table test of the remote's validation: a `secretRef` with an `http://`
  URL of its own domain answers 422 at `/remote/password/secretRef`; `internal/proxy/upstream`, a unit test of
  `credential.binding` with an http origin. Milliseconds, no data.
- **Dependencies:** [SR-127](module-09-outbound-proxy-mirror-virtual.md#sr-127) and
  [SR-297](module-15-ci-federation-assistant-docs-search.md#sr-297) are the sealed-value sides of the
  same host-only compare; [SR-138](module-10-stored-content-and-file-serving.md#sr-138) is the same
  missing https rule on another credential. Not related: [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027),
  [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027),
  [SR-126](module-09-outbound-proxy-mirror-virtual.md#sr-126),
  [SR-275](module-09-outbound-proxy-mirror-virtual.md#sr-275),
  [SR-158](module-13-backup-import-configuration-logging-cli.md#sr-158).

<a id="sr-328"></a>

### SR-328: An Ollama remote's own key keeps signing for whatever upstream a write names

- **Severity / CWE:** Info / CWE-441
- **Status:** Confirmed by reading that the key is created once and that no update asks about it. Suspicion for any
  impact: the signed text names the token URL, so a signature made for a new host is of use elsewhere only where a
  verifier does not hold the URL to its own address. That was not verifiable statically (the verifier is the
  upstream's).
- **Fixed:** 2026-12-24, with the change "a Terraform remote asks for its stored SSH, S3 and Google keys again when its address
  or the hosts they reach change" (package SRF-KEEP-1), by the last recommendation below: the choice is a decided one.
  Q-REPO-503 names the key an Ollama remote generated for itself as its one exception, with the reason; the code did not change.
  That an upstream's verifier refuses a signature made for another host was not verified.
- **Module:** Sweep: A stored secret is kept when a write changes who receives it or who directs its use
- **Location:** `internal/formatdata/ollama/remote.go:50-71` (`CreateRemoteKey`, "a remote that has a key keeps it"),
  `:128-152` (`SignTokenRequest`); `internal/formats/ollama/remotekey.go:170-200` (`TokenRequest`, `sameHost(realm,
  rc.Upstream)` at `:180`); `internal/app/wire_formats.go:1063-1078` (a creation hook, no update hook);
  `internal/repository/delegated.go:57-61` (`credentialMoves` knows `upstream`, `ssh`, `s3`, not this key).
- **Description:** the ed25519 key of an Ollama remote is an identity an administrator registers at the upstream
  (R-OLL-011, Q-OLL-10). It is generated in the transaction that creates the remote and sealed in
  `ollama_remote_keys`. A write that changes `remote.url`, a project Owner's on the delegated path included, keeps
  it: Q-REPO-503 asks for passwords, headers and source keys again, and nothing for this key. From then on the
  remote answers the new upstream's Bearer challenge with a token request signed by the same key. The sibling check
  `sameHost(realm, rc.Upstream)` is correct, but it follows the document's `url`, which is what moved.
- **Trigger condition:** an Ollama remote whose public key is registered at its upstream; a writer changes
  `remote.url` to a host of their own, which answers with a Bearer challenge on its own host.
- **Impact:** the new host learns the public key and gets signatures over `GET,<its own token URL>,<hash>` with a
  nonce and a time. The private key never leaves Quader, and the signature names the new host, so a correct verifier
  elsewhere refuses it. It becomes a relay only against a verifier that builds the URL from what the client says,
  as Quader's own hosted side does without `server.base_url` (the Info finding of module 2 on the Host header).
- **Fix recommendation:** bind the key to the origin it was created for: store the upstream's origin beside the key
  and, when a write changes it, generate a new key (the administrator registers the new public key) or refuse the
  write until the key is rotated. At least name the key in Q-REPO-503's list so that the choice is a decided one.
- **Regression test:** `internal/formatdata/ollama` or `internal/repository`: update an Ollama remote's `url` to
  another origin and assert that the stored public key differs afterwards (or that the write is refused). In
  process, milliseconds.
- **Dependencies:** same class as [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027) and
  [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027). Not related:
  [SR-127](module-09-outbound-proxy-mirror-virtual.md#sr-127),
  [SR-297](module-15-ci-federation-assistant-docs-search.md#sr-297),
  [SR-126](module-09-outbound-proxy-mirror-virtual.md#sr-126),
  [SR-275](module-09-outbound-proxy-mirror-virtual.md#sr-275),
  [SR-158](module-13-backup-import-configuration-logging-cli.md#sr-158),
  [SR-138](module-10-stored-content-and-file-serving.md#sr-138).

<a id="sr-329"></a>

### SR-329: A kept credential passes the move check when the stored `remote` section does not load

- **Severity / CWE:** Info / CWE-636 (not failing securely)
- **Status:** Confirmed by reading that the branch exists and what it lets through. Suspicion for reachability: no
  path was found that stores a `remote` section `parseStoredRemote` refuses today; it needs a row of another shape
  (an older build's, a hand edit, a later change of the type).
- **Fixed:** 2026-12-24, by the change "a Terraform remote asks for its stored SSH, S3 and Google keys again when its address or
  the hosts they reach change" (package SRF-KEEP-1; R-REPO-033, Q-REPO-740). Where the stored `remote` section does not load,
  nothing can be compared and every kept secret is asked for again.
- **Module:** Sweep: A stored secret is kept when a write changes who receives it or who directs its use
- **Location:** `internal/repository/delegated.go:51-61` (`remoteWriteRules`: `stored, _ = parseStoredRemote(...)`,
  then `stored != nil && ...` in all three members of `credentialMoves`), `:96-102` (`checkKeptCredential`),
  `:163-166` (`holdsReference`); `internal/repository/secrets_store.go:173-186` (`writeSecrets`).
- **Description:** the comment says a stored section that does not load "holds nothing to keep: the write is checked
  like a create". The sealed rows of the repository live in `repository_secrets`, not in the section, and
  `writeSecrets` keeps them whenever a row exists. With `stored == nil` every member of `credentialMoves` is false,
  so `{"set": true}` with a new `url` passes for every writer, the delegated Owner included. The neighbouring
  `pathMoves := stored == nil || ...` in `checkDelegatedRemote` takes the careful side; this one takes the open side.
- **Trigger condition:** a remote whose stored `remote` JSON does not parse into `RemoteSettings` while sealed rows
  exist; any update that keeps a secret and changes `url`.
- **Impact:** none today as far as read. If the precondition ever holds, Q-REPO-503 is off for that repository.
- **Fix recommendation:** set all three moves to true when `cur != nil` and the stored section does not load
  (`stored == nil` means "cannot compare", so a kept value is asked for again).
- **Regression test:** `internal/repository`, unit test of `remoteWriteRules` with a `cur` whose `Remote` is not a
  valid section and a `pending` keep: expect `secret_value_required`. Microseconds.
- **Dependencies:** the rule it weakens is the one behind [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027) and
  [SR-027](module-09-outbound-proxy-mirror-virtual.md#sr-027). Not related:
  [SR-127](module-09-outbound-proxy-mirror-virtual.md#sr-127),
  [SR-297](module-15-ci-federation-assistant-docs-search.md#sr-297),
  [SR-126](module-09-outbound-proxy-mirror-virtual.md#sr-126),
  [SR-275](module-09-outbound-proxy-mirror-virtual.md#sr-275),
  [SR-158](module-13-backup-import-configuration-logging-cli.md#sr-158),
  [SR-138](module-10-stored-content-and-file-serving.md#sr-138).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| Q-REPO-486, H-1024 in `docs/security/egress.md` | A declared account of a well-known repository (files of the configuration) follows the address a release ships; only an administrator's override that moves its hosts is refused. Agrees with the code: yes | Low | `internal/repository/upstream_ops.go:885-887`, `internal/repository/upstream_store.go:98` (`HasAccount` counts the stored account only), `internal/wellknown/reconcile.go:222-240` |
| H-3534 in `docs/security/egress.md` | The password of an `http://` outbound proxy crosses to the proxy in clear. Agrees with the code: yes | Low | `internal/outbound/proxies.go` (URL userinfo), `internal/outboundproxies/proxies.go:127-217` |
| H-1023 in `docs/security/egress.md` | The well-known repositories' address and account are an administrator's, with recent authentication and an audit event. Agrees with the code: yes, with the exception of the first finding above | Info | `api/openapi.yaml:21085-21089`, `internal/repository/upstream_ops.go:809-952` |
| H-610, H-970 in `docs/security/remote-repositories.md` | What a remote's writer may make Quader fetch and send. Agrees with the code: yes | Low | `internal/repository/delegated.go:133-191` |

## Checked and found sound

| Defence | Where |
|---|---|
| Any change of `url` (path included), a new `sendCredentials` host, `forwardAuthOnRedirect` switched on; `ansibleAuthURL` beside it | `internal/repository/delegated.go:184-191` (`credentialHostsWiden`) |
| Kept password, headers, SSH key and S3 keys are asked for again per kind of move, for every writer on the ordinary path | `internal/repository/delegated.go:96-131` (`checkKeptCredential`, `knownHostsWiden`, `sendHostsWiden`) |
| An Owner's new `secretRef` is refused; the held reference only at an unchanged place | `internal/repository/delegated.go:133-166` (`checkDelegatedRemote`) |
| Refuses `{"set": true}`: no kept secret goes to an unsaved endpoint | `internal/repository/upstream.go:214-215` (unsaved upstream test) |
| A reference is bound for the origin and for every `sendCredentials` pattern, a pattern only when all it can match is bound | `internal/repository/validate_remote.go:351-362`, `secret_ref.go:67-77` (`bound`, `BindsPattern`) |
| Origin is scheme, host and port; https only unless the origin is http; custom headers stripped off-origin; `Bound` at every hop | `internal/outbound/hop.go:52-248` (`CredentialPolicy`) |
| `FollowPastOrigin` and the same-host redirect mode carry no credential | `internal/outbound/follow.go`, `factory.go:347-393` |
| Token realm compared by scheme, host and port; token cache keyed by repository, config version and the credential's fingerprint | `internal/proxy/authenticator.go:248-260` |
| The exchange asks `Allowed` and `CredentialHost`, follows no redirect | `internal/proxy/credential_exchange.go`, `exchange.go` |
| The saved and the ephemeral client build the same policy from the document | `internal/proxy/upstream/client.go`, `clients.go:172-549` |
| Source credentials need https and the provider's hosts (AWS, Google) or the pinned SSH hosts | `internal/proxy/upstream/source.go:140-320` |
| `authUrl` must be on the upstream's host; the engine checks `CredentialHost` again | `internal/repository/validate_ansible.go:64` |
| The address operation and the reconcile compare origin (scheme, host, port) and `sendCredentials` patterns; the reconcile removes a stored account whose hosts move | `internal/repository/upstream_ops.go:881-894` without `account`, `internal/wellknown/reconcile.go:222-279` |
| A declared account refuses an administrator's address that moves its hosts | `internal/repository/upstream_ops.go:885-887` (`configuredRefusal`) |
| The account operation takes a value only and refuses a declared account | `internal/repository/upstream_ops.go:932-952`, `:1029-1041` |
| An ordinary patch cannot touch the remote section of a well-known repository | `internal/repository/upstream_managed.go` |
| A client certificate is chosen only for an upstream host in its own `hosts` | `internal/repository/outbound_proxy.go` (`checkClientCertificate`) |
| Create and delete only, no update that could move a stored key | `internal/clientcerts/store.go`, `parse.go:185-210` |
| Fails closed when the host pattern does not parse | `internal/outbound/certificates.go:57-101` (`presents`) |
| A kept password is refused when the proxy's host changes (the scheme and port side is the reported finding) | `internal/outboundproxies/proxies.go:127-217` (`checkPassword`) for the host |
| No connection test that could send the stored password to an unsaved proxy | `internal/outboundproxies/store.go` |
| Endpoint https or loopback; kept key refused across a host change; no redirect followed (the port side is the reported finding) | `internal/agent/settings.go:304-430`, `:480-696` |
| Realm must be the upstream's host and effective port; the signature goes to the origin only | `internal/formats/ollama/remotekey.go:127-200` |
| Compare scheme, host and port | `internal/importer/client.go:274`, `internal/formats/generic/names.go:87`, `internal/mirror/discover/discover.go:497`, `internal/bastion/engine/respond.go:277` |
| The user's token goes to the provider's configured API only; paging takes a parameter, never a URL from the answer | `internal/ci/issuers_browse.go`, `internal/ci/browse/browse.go` |
| Discovery endpoints https and issuer equality; the token request with the client secret follows no redirect | `internal/auth/oidc/flow.go`, `provider.go` |
| Signs for an administrator-typed https origin; Quader sends no stored secret there | `internal/downloadlinks/testlink.go`, `hosts.go` |
| A link's secret is shown to its creator once and bound to its item | `internal/filelinks/filelinks.go` |
| A preset holds no credential | `internal/repository/registry_presets.go` |
| Replay only narrows | `internal/repository/journal_replay.go` |
| A moved repository keeps its remote's secrets; the mover is a config writer or Owner of both projects and the destination does not change | `internal/project/move.go` |
| Mirrors the server's list of destinations | `internal/tfprovider/repository_secret.go` (`credentialDestinations`) |
| No API writes their endpoints; configuration only | `internal/vuln/scanner/pull.go`, `internal/malware/scanner/service.go` |
| Configuration files only, no API write that keeps a secret | `internal/config/storage_connections.go`, `bastion_role.go`, `trace.go` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| `internal/blob/s3/credentials.go`, the backup and restore targets | Reported by modules 10 and 13; not read again |
| `internal/bastion` main client and handover beyond `engine/respond.go:277` | Module 12's; only the origin compare was read |
| `internal/importer` beyond `client.go:274` | Only the sibling compare was read |
| `internal/tfprovider` beyond `repository_secret.go` | Client side |
| Tracing, Valkey and database plaintext switches of the configuration | Read for the write paths only, not in depth |
| `web/` | The UI's own "enter it again" dialogs were not traced; the server decides |
| The verifier of ollama.com | Not verifiable statically |

## Notes

- The well-known address operation compares the origin; an ordinary remote compares the whole `url`
  (`credentialHostsWiden`). A path change on the same origin keeps a well-known account without asking. The spec
  says "a change of the origin of `url`" for this operation, so it is a decided difference, not a finding.
- `internal/repository/registry_presets.go:123-124` accepts the same host patterns with `sendCredentials` as a
  remote, a bare `*` included. It shares the fix of [SR-126](module-09-outbound-proxy-mirror-virtual.md#sr-126).
- `internal/clientcerts/parse.go:185-210` admits `*` as a certificate's host and carries no port. It is the
  administrator's own entry, and a TLS handshake gives away no key.
- `knownHostsWiden` compares host names, not the pinned host keys. Public-key authentication gives away no key
  either, so a changed pin moves no secret.
- A project Owner may set `outboundProxy.mode` back to `default` while keeping the credential. For an `http://`
  upstream the default proxy then sees it; Q-REPO-193 fixes the Owner's modes, and plain http is warned about.
- `holdsReference` compares the stored password's reference whatever field the Owner sends it in.
- `internal/formathost/grants.go:77` (`xetLink`) uses `HasPrefix` without a segment boundary, and grants bind the
  host name only. Outside this class; left for the sweep that owns path prefixes.
- `internal/tfprovider/repository_secret.go` (`credentialDestinations`) must follow any change of the server's list
  of moves, the fixes above included.
- The connection test of the assistant sends the stored key with `{"set": true}` (`api/openapi.yaml:20379`); its
  host rule is the one of [SR-297](module-15-ci-federation-assistant-docs-search.md#sr-297).
