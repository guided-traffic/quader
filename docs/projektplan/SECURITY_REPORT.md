# Quader · Security review report

Defensive review of the source tree at commit `49704f74cf` (2026-12-18). Static review only: no code was changed, nothing
was built, run or sent to a running system. The findings are written so that a later session can hand them to several
agents in parallel: each has its place, its trigger, its fix and its test, and names the findings it depends on.

Status of this file: **in work**. The review runs module by module, one reviewer at a time; the table under
[Review progress](#review-progress-and-how-to-continue) says which modules are in. A finding is entered as its module's
reviewer reported it, with its own status (Confirmed or Suspicion); it is not checked a second time here, the fixing
session does that (owner, 2026-12-18). The ids are provisional until the last module is in, then the findings are sorted
by severity and renumbered and the summary table is filled.

## Review progress and how to continue

**State (2026-12-23):** the review starts again from module 1, on the owner's word of 2026-12-23 ("NEIN STOP!!!! Kannst
von Vorne anfangen."), with every reviewer on the model and effort he named. Every module is reviewed at the code of
commit `4cbed434e1`, the reviewers run in parallel ("Du kannst nun kompllet parallel arbeiten."), and nothing is fixed
("Jetzt also erstmal alles Sammeln ohne direkt zu fixen."). What stands below (SEC-001 to SEC-057 and the tables) is the
earlier run's result: modules 1 to 9 at `49704f74cf` (2026-12-18), module 10 at `4cbed434e1`. The new run reads each of
those findings again at today's code and replaces this file's findings and tables when it is entered. Modules 18 and 19
were added by the development agent: seven formats were built after the first commit, and a few shared packages were
named by no module's scope. The catalogue of [features](../features/security-scanning-and-curation.md) already uses
`SEC-<n>`, so the final ids get the prefix `SR-`.

A session that continues the review reads this section, takes the first module whose status is not `done`, starts one
reviewer for it with the common brief and the module's scope and focus below, and enters the result: findings under
[Findings](#findings) with the next free id, documented gaps in their table, the sound defences and the unread parts in
theirs, every asymmetric-crypto use in the [inventory](#asymmetric-cryptography-in-use), and the module's status here. A reviewer that was stopped in an
earlier session cannot be resumed from another session: its module starts again.

When every module is `done`: sort the findings by severity, renumber them `SR-001` upward, fix the cross-references
under "Dependencies", fill the summary table, and replace this section's first paragraph by the date the review ended.

| # | Module | Status | Findings |
|---|---|---|---|
| 1 | HTTP edge | open (starts again) | |
| 2 | Authentication | open (starts again) | |
| 3 | Authorization core | open (starts again) | |
| 4 | Management API handlers, files a to m | open (starts again) | |
| 5 | Management API handlers, files n to z | open (starts again) | |
| 6 | Registry formats and uploads (OCI, Ollama, Hugging Face, Helm) | open (starts again) | |
| 7 | Language formats (npm, PyPI, Cargo, Go, Maven, NuGet) | open (starts again) | |
| 8 | OS and infrastructure formats (deb, rpm, apk, conda, Ansible, Terraform, generic) | open (starts again) | |
| 9 | Outbound requests, proxy, mirror, virtual (SSRF) | open (starts again) | |
| 10 | Stored content and file serving | open (starts again) | |
| 11 | Cryptography, repo-wide, and the signing packages | open (starts again) | |
| 12 | Bastion | open (starts again) | |
| 13 | Backup, import, configuration, logging, CLI | open (starts again) | |
| 14 | Scanners, external processes, the format host | open (starts again) | |
| 15 | CI federation, the assistant, documentation search | open (starts again) | |
| 16 | SQL and coordination, deployment artefacts, secrets in the repository | open (starts again) | |
| 17 | Web UI and untrusted markup | open (starts again) | |
| 18 | Formats added after the first commit (Composer, Conan, CRAN, Hex, pub, RubyGems, VS Code extensions) | open (starts again) | |
| 19 | Shared format machinery and packages no module names | open (starts again) | |

<details>
<summary>The common brief every reviewer gets</summary>

```markdown
# Common brief: defensive security review of Quader (read-only)

Repository: <the checkout> (Go backend, ~1M lines; Angular UI under web/).
Quader is a self-hosted artifact repository manager (OCI, npm, Maven, PyPI, deb, rpm, ... as local, remote/proxy and virtual
repositories). It is pre-alpha. The maintainer asked for a defensive security review whose findings are fixed later in a
separate session. Trust boundaries: public HTTP API, file uploads, upstream registries (untrusted answers), plugin/scanner
processes.

## Hard rules
- READ-ONLY. Change no file in the repository, create no file in it, run no git command that changes state.
- Do not run builds, `go test`, servers or anything against a running system. Static review with Read/grep only.
- Write no working exploit and no attack payload. A description of the trigger condition, or a sketch of a unit test
  that would show the flaw in the local test setup, is the evidence.
- Do not spawn further agents.

## Method
- Trace untrusted input from its entry point to the sink. Read the middleware/stages in front of a handler before you
  claim a missing check: much is enforced centrally (authentication stage, authorization enforcement point, request
  bounds, egress policy).
- Every finding must be verified in the code you read. Mark it `Confirmed` only if you traced the whole path
  (entry -> missing/incorrect check -> sink). Otherwise mark it `Suspicion` and say exactly what you could not verify.
  Never drop an uncertain finding silently, and never present an assumption as a fact.
- The project documents its known gaps under docs/security/*.md and docs/spec/*.md with ids like `H-123`. If your
  finding is already written down there as a known/accepted gap, still report it but add `Documented: H-<id> (<file>)`.
  Grep the id space before reporting (`grep -rn "<keyword>" docs/security`). Prefer undocumented code-level flaws.
- No style nits, no generic best-practice advice without a concrete code location, no findings in *_test.go or test
  helpers unless production code imports them.
- Severity scale: Critical / High / Medium / Low / Info. Be honest: an unauthenticated remote compromise is Critical, a
  defence-in-depth gap is Low/Info.

## What to return (your final message, English, nothing else)
1. `## Findings` - at most 12, most severe first, each exactly in this shape:

### <short title>
- Severity / CWE: <e.g. High / CWE-22>
- Status: Confirmed | Suspicion
- Location: `path/file.go:line` (function names; several locations allowed)
- Description: what is wrong and why
- Trigger condition: who can trigger it, with which role/credential, under which configuration (no payloads)
- Impact: what an attacker gains
- Fix recommendation: concrete, with a short code sketch where it helps
- Regression test: description or sketch of a test, with the package it belongs in
- Documented: H-<id> or `no`
- Related: other findings of yours it depends on, or `none`

2. `## Checked and found sound` - one line each, with the file that implements the defence (max 15 lines).
3. `## Not covered` - what in your scope you did not read, and why.

Be thorough rather than fast, but stay inside your scope.
```

</details>

<details>
<summary>Scope and focus per module</summary>

**1 · HTTP edge** (done). `internal/httpserver`, `internal/api/{edge,dispatch,login,rawfiles}`, `internal/{webui,wellknown,docserver,docsite,statusbadge,avatar,legaltext,hopmark}`, of `internal/api/v1`: `cors.go`, `bound_host.go`, `endpoint_ratelimit.go`, `ratelimit.go`, `idempotency.go`, `request_bounds.go`, `decode.go`, `etag.go`, `path.go`, `paging.go`, `handlers.go`; `internal/auth/csrf_routes.go`.

**2 · Authentication.** `internal/auth` with every subpackage (session, oidc, token, principal, clilogin, registrytoken, jws, downloadgrant, ollamakey, scope), `internal/scim`, `internal/clientcerts`, of `internal/api/v1`: `auth_patch.go`, `auth_services.go`, `authsettings_api.go`, `cli_login_api.go`, `sessions_api.go`, `tokens_api.go`, `technical_tokens_api.go`, `upload_tokens_api.go`, `users_api.go`, `groups_api.go`, `scim_api.go`, `client_certificates_api.go`, `preferences_api.go`; the handlers of `internal/api/login`.
Focus: session creation, fixation, rotation, expiry, revocation; entropy, storage and comparison of session ids and tokens; the local administrator's password (hash, parameters, brute force, enumeration); OIDC login (state, nonce, PKCE, redirect and return URL, issuer, audience, algorithm allow-list and confusion, JWKS fetch, claim mapping, account linking by e-mail); the hand-written JWS; registry tokens, scan tokens, download grants (scope, replay); the CLI login; client certificates; SCIM (what its token may do); a token minting a broader token; IDOR on tokens and sessions of another user; credentials in URLs or logs; lockout as denial of service. Every use of RSA with file and line, and whether it verifies third-party material or is Quader's own key.

**3 · Authorization core.** `internal/{authz,visibility,project,rowfilter,managed,qname,repository}`, of `internal/api/v1`: `access.go`, `authorize.go`, `authz_api.go`, `authz_explain_api.go`, `roles.go`, `subject.go`, `visibility_api.go`, `ownership_api.go`, `effective_api.go`, `namespace_api.go`, `projects_api.go`, `project_*.go`, `repositories_*.go`, `repository_*.go`, `managed_api.go`; compared against `docs/security/{permissions,visibility,delegated-administration}.md`.
Focus: default-allow and fail-open on errors; decision caches after a revocation; a Valkey value deciding access; escalation (a role above one's own, another project, public where forbidden, instance administrator); delegated administration; what `internal` includes; a virtual repository reading what a member denies; existence oracles; batch endpoints authorizing one element; name confusion (case, Unicode, reserved names); row filters on lists but not on reads by id; a stored upstream credential readable through the API; mass assignment in PATCH; check and act apart in time.

**4 · Management API handlers, files a to m.** The non-test, non-generated files of `internal/api/v1` from `a` to `m` that no other module names: `ansible_*.go`, `answer_marks.go`, `attestation_api.go`, `audit_*.go`, `avatar_api.go`, `backups_api.go`, `cache_api.go`, `claims_api.go`, `cleanup*.go`, `conntest_stream.go`, `copy_api.go`, `deb_*.go`, `delivery_*.go`, `dependents_api.go`, `deprecation_api.go`, `docs_search_api.go`, `document*.go`, `download_links_api.go`, `download_syncs_api.go`, `encryption_api.go`, `endpoints_api.go`, `external_issue.go`, `file_links_api.go`, `generic_latest.go`, `guide_api.go`, `index_state.go`, `items_api.go`, `jobs_api.go`, `legal_api.go`, `limits_*.go`, `malware_*.go`, `migrations_api.go`, `mirror_api.go`.
Focus, per handler: the caller is authorized for the exact object addressed (ids from path, query and body against the project the permission was checked on); administrator-only operations gated; secrets in answers; mass assignment; unbounded lists and expensive queries for low-privileged callers; formula injection in exports; SSRF through user-supplied URLs and the egress policy; streaming endpoints leaking answers of internal services; copy and move checking both ends; download and file links (entropy, expiry, scope, revocation); who reads whose audit events.

**5 · Management API handlers, files n to z.** The same for `n` to `z`: `npm_versions.go`, `oci_settings_api.go`, `ollama_*.go`, `outbound_proxies_api.go`, `overview_api.go`, `package_embedded_api.go`, `packages_*.go`, `patch.go`, `properties_api.go`, `registry_presets_api.go`, `reindex.go`, `remote_downloads_api.go`, `resolution_api.go`, `scanners_api.go`, `search_*.go`, `services.go`, `setup_*.go`, `signatures_*.go`, `signing_*.go`, `status_badges_api.go`, `storage_*.go`, `store.go`, `system_*.go`, `tasks_api.go`, `terraform_*.go`, `trash_api.go`, `upstream_*.go`, `usage_api.go`, `vulnerabilities_*.go`, `yank_api.go`.
Focus: as module 4, and: storage connections, `system_*`, outbound proxies, signing keys, scanners, log levels and support bundles gated to instance administrators; answers leaking object-store keys, proxy passwords, upstream credentials, private keys; search and overview returning rows the caller may not read (filter after the page, counts as oracle); template use and embedded tokens in setup snippets; SSRF in `setup_verify.go`, `setup_upstream.go`, `upstream_*.go` and the connection tests; upstream README markup; trash, restore and yank across repositories; key generation algorithm and size in `signing_keys.go`.

**6 · Registry formats and uploads.** `internal/formats/{oci,ollama,huggingface,helm,chartarchive}`, `internal/formatdata/{oci,ollama}`, `internal/api/registry`, `internal/uploads`, the top level of `internal/formats` and `internal/formathost` as these formats use them; `docs/security/{oci-*,upload-sessions,huggingface,ollama-content}.md`.
Focus: authorization on every route, cross-repository blob mount and blob existence per repository, catalog and referrers; upload sessions (id entropy, binding to principal and repository, offsets, size limits, digest verified against the bytes, clean-up, quota); manifests (size, media type confusion, referenced blobs, tag rules, digest and name parsing reaching a storage key); remote mode (trust in the upstream's `Www-Authenticate` realm, the client's `Authorization` forwarded upstream, redirects with credentials, digest of pulled content, cache poisoning through a virtual repository); Hugging Face (gated models, LFS and xet pointers, resolve URLs, paths inside a repository); Helm (archive parsing, index generation from chart metadata, YAML); unbounded reads.

**7 · Language formats.** `internal/formats/{npm,pypi,cargo,go,maven,maven2,nuget}`, `internal/formatdata/{npm,nuget}`; `docs/security/{npm,nuget-*}.md`.
Focus, per format: authorization on publish, unpublish, yank, dist-tag and owner routes and on reads; the client protocol's login and token routes; name, version and file-name validation reaching storage keys or index paths (encoded slashes, `..`, scopes, Maven paths, Go's `!` escaping, case collisions); the publish body (size, base64 attachments, archive and XML parsing, bombs); client-supplied checksums verified or stored blindly; metadata rewriting for remote and virtual repositories (an upstream-controlled URL fetched by the server or served to clients); dependency confusion between local and remote members; upstream metadata in HTML (PyPI simple index); Go's sumdb proxying; NuGet URLs built from the Host header; version immutability.

**8 · OS and infrastructure formats.** `internal/formats/{deb,rpm,apk,conda,ansible,terraform,generic,catalog,clamav}`, `internal/formatdata/{deb,rpm,ansible,terraform}`; `docs/security/{deb-*,ansible*,terraform}.md`.
Focus: parsers of hostile archives and binaries (lengths from the file used for allocation, offsets, entry counts, bombs, recursion, panics, links, traversal where anything is written to a path); field injection from an uploaded package into a generated index (deb `Packages`/`Release`, rpm repodata, `APKINDEX`, conda `repodata.json`, Galaxy and Terraform registry JSON); index signing (key, algorithm; every RSA, DSA, SHA-1, MD5 use and whether the ecosystem forces it); pool and by-hash paths; generic repositories (served type and disposition); Terraform download URLs and discovery; Ansible collection parsing and doc generation; remote and mirror modes (trust in upstream indexes, signature and by-hash verification, URL rewriting); authorization on upload and delete.

**9 · Outbound requests, proxy, mirror, virtual.** `internal/{outbound,outboundproxies,upstreamurl,hostpattern,proxy,remotecache,fills,cache,mirror,remotecuration,virtual}`, `internal/api/v1/conntest_stream.go` and what it calls; `docs/security/{egress,remote-repositories,remote-curation,mirror,upstream-downloads}.md`.
Focus: every outbound request built through the outbound factory (list the bypasses: `http.Client{}`, `http.DefaultClient`, `http.Get`, `net.Dial`, `tls.Dial` outside tests); the egress policy (check on the resolved address at dial time, IPv4-mapped IPv6, link-local, metadata addresses, the default); redirects (re-checked per hop, credentials dropped across hosts); behaviour through an outbound proxy; who may set an upstream URL; connection tests and error messages as an oracle; upstream credentials (storage, returned, sent to another host); cache keys, negative caching, a reader causing a fill that others are served, upstream header passthrough; limits on upstream reads; TLS verification and who may switch it off; resolution order of virtual repositories; URL lists from upstream documents in mirror and curation jobs; header injection into upstream requests.

**10 · Stored content and file serving.** `internal/blob` with every subpackage, `internal/{files,filelinks,downloadlinks,items,packages,properties,quota,limits,cleanup,workmem,syncwrite}`; `docs/security/{stored-content-*,file-transfer,file-links,download-links,object-store-connections}.md`.
Focus: the encryption of stored content (algorithm, nonces, key derivation and wrapping, every segment authenticated, truncation, reordering and swap, binding to the object key, plaintext released before authentication, rotation, destruction, unencrypted legacy objects); object keys from digests; deduplication as an existence oracle or a way to read by hash; spool and temp files (place, mode, names, links); the S3 client (presigned URLs, parameters from user input, TLS, credentials); ranges, type, disposition and nosniff on served files; file and download links (entropy, hash at rest, expiry, revocation, scope); path handling; properties; quota and limit races and overflows; garbage collection deleting referenced or foreign content; weak hashes trusted for integrity. Every MD5, SHA-1 and asymmetric use with file and line.

**11 · Cryptography, repo-wide, and the signing packages.** `internal/{signatures,signing,openpgp,repokeys,secrets,tlsfiles}`, `internal/auth/jws`, `internal/blob/{keys,blobcrypt}` (the primitives), the TLS and key settings of `internal/config` and `internal/httpserver`, and the three `InsecureSkipVerify` with `VerifyConnection` sites: `internal/cluster/kv/valkey_tls.go`, `internal/meta/postgres/connect.go`, `internal/observability/otlp.go`; `docs/security/{artifact-signatures,repository-signing-keys,transport-encryption,tokens-and-credentials,stored-content-keys}.md`. Up to 20 findings.
The owner's policy: no RSA, post-quantum schemes where possible (check what Go 1.27 offers before recommending). Deliver (A) an inventory of every asymmetric use in non-test code with file, line, algorithm, purpose and class (1: Quader owns the key; 2: third-party material whose ecosystem dictates the algorithm, with the minimum sizes and hashes enforced; 3: test code reachable from production). First pointer: `crypto/rsa` is imported in `internal/auth/{jws,oidc}`, `internal/{clientcerts,config,repokeys,repository,signing}`, `internal/proxy/upstream`, `internal/formats/apk/**`, `internal/signatures/{anchors,scheme/apkrsa,scheme/rawkey,scheme/sigstore}`; no post-quantum package is imported anywhere. (B) TLS: minimum version, suites, curve preferences (is the hybrid key exchange switched off by an explicit list), client authentication, the internal CA's algorithm and validity. (C) Findings: keys Quader generates; signature verification flaws (unsigned accepted, wrong bytes, OpenPGP expiry, revocation, usage flags and weak hashes, algorithm from an untrusted header, CMS chain building and timestamps, Sigstore identity policy and TUF root); the signature gate failing open; who adds a trust anchor; `math/rand` in `internal/authz/engine.go`, `internal/cluster/kv/valkey.go`, `internal/remotecuration/queue/service.go`, `internal/mirror/policy.go`, `internal/bastion/cache/sweep.go`, `internal/backup/create/diff.go`, `internal/meta/postgres/retry.go`; comparisons that are not constant-time; secret hashing; AES key sizes and nonces; one HMAC key for several purposes; private keys at rest, exported or logged; hard-coded keys.

**12 · Bastion.** `internal/bastion` with every subpackage, `internal/bastionmain`, `internal/api/bastionmark`, `cmd/quader-bastion`, `internal/api/v1/bastion_*.go`; `docs/security/{bastion,bastion-handover}.md`, `docs/spec/bastion.md` first, for the trust model and the many documented gaps.
Focus: the link to the main installation (how the bastion proves itself, what a stolen credential reads or writes, replay, TLS, feed integrity); what a taken-over bastion can make the main installation do; what an internet client can make the bastion do (routing, cache keys and poisoning, cache filling as amplification, paths on disk from request input, reaching content not published to this bastion, client credentials forwarded); the GUI pages (`html/template` or `text/template`, escaping of names, descriptions and README, JSON-LD in `seo.go`, refusal pages reflecting input); handover (redirect targets, signed links); rate limits and the client address; usage reported back (spoofed counters, injection); settings pushed from the main installation; secrets on the bastion's disk.

**13 · Backup, import, configuration, logging, CLI.** `internal/{backup,journal,importer,maintenance,sysstate,support,config,secrets,app,observability,audit,errs,panics,tfprovider}`, `cmd/{quader,quader-docs,terraform-provider-quader}`, of `internal/api/v1`: `backups_api.go`, `system_support_bundles_api.go`, `system_log_levels_api.go`; `docs/security/{backup-and-restore,import,audit,data-and-secret-flow,settings}.md`.
Focus: the backup format (age recipients and whether a post-quantum recipient is used, passphrase mode, authenticity of a backup, a writer to the target forging rows or paths at restore, bombs, secrets in clear); the importer (source URL and credentials, trust in imported metadata); journal shipping (integrity, replay); support bundles (contents, redaction, who downloads); configuration (inline secrets, file modes, insecure defaults, default passwords or keys, `allow_insecure` switches, fail-open defaults); logs, audit rows and traces holding credentials, cookies, link tokens or upstream URLs with a password; log injection; errors rendered to clients; audit completeness and tamper resistance; CLI commands taking or printing secrets; the Terraform provider (sensitive attributes, token in state, TLS switches).

**14 · Scanners, external processes, the format host.** `internal/vuln` and `internal/malware` with every subpackage, `internal/{formathost,sidecar,scanreport}`, `internal/api/scanlisten`, `internal/app/wire_scanner.go`, `cmd/quader-grype`; `docs/security/{image-scanning,vulnerability-scanning,malware-scanning,clamav-definitions,scanner-replicas}.md`.
Focus: every `exec.Command` (`internal/vuln/imagescan/{analyser,grype}.go`): arguments, environment, directory and paths from untrusted input, values starting with `-`, the inherited environment, temp directories, limits, the child's output parsed as untrusted; the scanner links' mutual TLS (exact names, an empty expected name); scan tokens enforced on the scan listener; scanner answers treated as untrusted (marking an image clean, findings for another image, markup or `javascript:` links reaching the UI); the clamd client, the unpacker (traversal, links, bombs, depth), the model check (pickle opcodes, robustness, does it ever load a model); the gate (fail-open when the scanner is down or the file too large, download before the verdict, bypass through a virtual repository, a blob mount, a download link or the bastion); signature database updates (verification, downgrade); advisory sync (sources, TLS, archives, markup); what the project's "plugin system" really is (`hashicorp/go-plugin` is in `go.mod`: where is it used) and what a format implementation can do to the host.

**15 · CI federation, the assistant, documentation search.** `internal/ci` with every subpackage, `internal/auth/{ci_principals,issuer}.go`, `internal/api/v1/ci_*.go`; `internal/{agent,docssearch,manual}`, `cmd/{quader-docs-search,quader-docs}`, of `internal/api/v1`: `agent_api.go`, `agent_usage_api.go`, `docs_search_api.go`, `guide_api.go`; `docs/security/{ci-federation,agent}.md`.
Focus, CI: token validation at the exchange (issuer exact match, audience, times, algorithm allow-list, discovery and JWKS fetch through the egress policy, `jwks_uri` on another host), replay, claim mapping (anchoring, wildcards across `/`, case, fork pull requests, mutable names against immutable ids, user-controlled claims), who creates issuers, mappings and delegations and with what ceiling, auto-provisioning from claims, lifetime and scope of the issued credential, rate limit of the unauthenticated exchange. Focus, assistant: whose authority a tool call carries, prompt injection through content the assistant reads leading to tool calls or exfiltration, confirmation of writes, what is sent to the model endpoint, who sets the endpoint and its key, conversations of another user, usage limits, an MCP endpoint and its authentication; the documentation search (query handling, paths in `serve`, where the embedding model's files come from and their integrity), templates in `internal/manual/site.go`.

**16 · SQL and coordination, deployment artefacts, secrets in the repository.** `internal/meta` (hand-written SQL, the `.sql` sources and migrations; not the generated Go of `postgres/q`), every place in the repository that assembles SQL text, `internal/{jobs,cluster,cache}`; `deploy/{helm,compose,dev,ui-dev}`, `Containerfile`, `Makefile`, `hack/`, `.github/workflows`, `renovate.json`, `terraform/`; `docs/security/{isolation-and-coordination,search}.md`.
Focus: SQL built with `fmt.Sprintf` or concatenation, `ORDER BY` from request parameters, manual quoting of identifiers, `LIKE` without escaping, `to_tsquery` and PostgreSQL regular expressions with user input, advisory-lock keys, the grants of the application logins and whether the audit tables are append-only, the authorization filter of search inside the SQL; job payloads choosing the job kind; Valkey keys and scripts from user input. Deployment: security contexts, service account and RBAC, NetworkPolicy defaults, Secrets rendered into ConfigMaps or environment variables, default passwords in `values.yaml`, examples with real-looking credentials, image pinning and user, scripts that download and execute without a checksum, workflow injection and permissions, unpinned actions. Secrets: private keys, tokens, passwords, kubeconfigs in non-test paths; test fixtures embedded by production code.

**17 · Web UI and untrusted markup.** `web/src` and the build configuration under `web/`, `internal/formats/untrusted`, every caller of goldmark and bluemonday, `internal/webui`, `internal/formats/{guide,setup}.go`, `internal/api/v1/setup_snippets.go`; `docs/security/{untrusted-markup,documentation,ui-asset-store,user-avatars}.md`.
Focus: Angular sinks (`[innerHTML]`, `bypassSecurityTrust*`, direct DOM writes, programmatic `href`, `window.open`, `location`), untrusted SVG, client-side markdown, rendering of README, descriptions, vulnerability texts, assistant output, audit details and property values; iframes; `postMessage` without an origin check; return URLs in the router; where credentials live in the browser, secrets in URLs; the CSRF token sent to other origins; runtime third-party resources; values of another user interpolated into shell snippets a reader copies; the sanitiser policy (elements, attributes, schemes, `style`, clobbering), sanitise-then-transform order, sanitised documents served from the application origin; the quality of the Content-Security-Policy and Trusted Types.

**18 · Formats added after the first commit.** `internal/formats/{composer,conan,cran,hex,pub,rubygems,vsx}`, the helpers `internal/formats/{indexhold,yamlscan}`, their stores under `internal/formatdata/`, their pages under `docs/spec/formats/`. Up to 15 findings.
Focus, per format: the focus of modules 7 and 8 (authorization on every write and read route and the client's login routes; the fine-grained decision made unconditionally before the commit; name, version and file-name validation; the publish body bounded and its parts counted; archive, Ruby marshal, YAML, DCF, protobuf and XML parsers on hostile input; field injection into generated indexes; documents read differently by Quader and by the client; costs not bounded by the input; client checksums; remote and virtual modes with upstream signatures, upstream-named URLs and markup; index signing and every MD5, SHA-1 and asymmetric use).

**19 · Shared format machinery and packages no module names.** `internal/formats/{all,indexbuild,versionkey}`, `internal/formatdata/{indexjob,layersweep}`, `internal/{bidi,textfold,servefacts,buildinfo}`, of `internal/tools` and the top-level `tools/` and `perf/` only what production code imports, a release ships or a CI workflow runs; then every directory under `internal/` and `cmd/` that the scope of no module 1 to 18 names (list them and compare).
Focus: index builds and index jobs (whose authority a background build runs with, input from stored rows treated as trusted, unbounded work per job, panics); the sweep of layers and blobs deleting what is still referenced; version keys and text folding used for identity or ordering (collisions, Unicode confusables, bidirectional control characters shown in the UI or written to logs); facts served about the build; tools a release runs on untrusted input.

</details>

## Summary

| ID | Title | Severity | Status | File |
|---|---|---|---|---|

## Findings

### SEC-001: A request's route family is decided by a substring, so a routed request skips the rate limits

- **Severity / CWE:** Medium / CWE-436 (interpretation conflict), CWE-770
- **Status:** Confirmed (classification and the skipped stages read in the code; the cost of one such request and the
  ingress routing of a real cluster are not verified)
- **Module:** HTTP edge
- **Location:** `internal/httpserver/surface.go:43-63` (`familyOfPath`, the `strings.Contains` at line 49), `:82-84`
  (`exchangeBelowRegistry`), `:96-106` (`servesPath`); `internal/httpserver/router.go:338-344` (`Router.ServeHTTP` routes
  by pattern, `servesPath` is asked only in `fallback`); `internal/api/v1/ratelimit.go:163,198,424,440-446`
  (`familyServed`, `apiRequest`); `internal/api/v1/answer_marks.go:204`; `internal/auth/stage.go:692-705`
  (`noCredential`); `internal/api/rawfiles/handler.go:125-130`
- **Description:** Routes are registered by the family of their *pattern*, but every chain stage asks
  `Endpoint.ServesRequest(r.URL.Path)`, which classifies the decoded *request path*. Any path that contains
  `/-/npm/v1/oidc/` is classified `ci_exchange`. The stages take "family not served" to mean "this will be a 404" and
  step aside, but the router still dispatches to the matching wildcard pattern. On role `api` every
  `/api/v1/…/content/{path...}` path with that segment sequence (and any single-segment parameter through an encoded
  slash, because ServeMux matches the escaped path while the stages read the decoded one) is "not served" yet routed; on
  role `packages` the same holds for `/files/{projectKey}/{repoKey}/{path...}`. The chart always runs the split roles, so
  this is live in every chart installation; one `all`/`web` process with the default surface is not affected.
- **Trigger condition:** Any client that reaches an `api` or `packages` replica (anonymous where the endpoint admits
  anonymous requests, otherwise any token holder) sends a path whose wildcard part contains the segment sequence
  `-/npm/v1/oidc/`. No special configuration.
- **Impact:** For such a request the general rate-limit classes, the protocol stage with the download limits and blocks,
  the API handler timeout, the secret-aware compression and the API response headers are skipped, and so is the hard
  limit "anonymous never passes an unsafe method on /api/v1". No access gain was traced: the shared authorization step
  (`internal/api/v1/authorize.go:437-470`) still refuses anonymous callers. What remains is an unlimited request rate
  against `/files/` and `/api/v1` handlers and files below such a path that escape the download limits.
- **Fix recommendation:** Decide the family from the matched pattern, and make "not served" always mean "not routed".
  ```go
  // surface.go: anchor the exchange instead of searching for it
  case path == "/api/v1/auth/oidc/token", strings.HasPrefix(path, "/-/npm/v1/oidc/"):
      return config.SurfaceCIExchange

  func exchangeBelowRegistry(path string) bool {
      a, ok := qname.ParseAddress(path)
      return ok && a.Family == qname.FamilyAPI && a.Format == "npm" && strings.HasPrefix(a.Rest, "-/npm/v1/oidc/")
  }

  // router.go, ServeHTTP: refuse before the mux, not only in fallback
  if r.servesPath != nil && !r.servesPath(req.URL.Path) { r.fallback(w, req); return }
  ```
  Better: let `ServesRequest` take `FamilyOf(router.Pattern(req))`, so one source decides both.
- **Regression test:** `internal/httpserver`: for each role's endpoint and each registered wildcard pattern build a path
  whose wildcard part holds `-/npm/v1/oidc/x` (literal, and with encoded slashes in a single-segment parameter) and assert
  that "the mux matches a pattern other than the catch-all" implies `ep.ServesRequest(path)`. `internal/api/v1`: on a
  role-`api` endpoint, burst+1 requests to the content route with such a path end in a 429. `internal/api/rawfiles`: the
  same for `/files/` on role `packages`.
- **Dependencies:** none. The documented gap H-544 (below) is in the same stage.

### SEC-002: The UI's `script-src 'self'` admits stored user files, because the uploader chooses the served Content-Type

- **Severity / CWE:** Low / CWE-693 (defence in depth for CWE-79)
- **Status:** Confirmed for the gap in the policy; no injection point was found that makes it exploitable today
- **Module:** HTTP edge
- **Location:** `internal/webui/csp.go:20`; `internal/api/rawfiles/handler.go:633-659` (`mediaType`);
  `internal/api/edge/content.go:90` (`ServeItem`); `internal/httpserver/content/content.go:57-96` (`Wrap`)
- **Description:** The UI, `/files/…` and `/api/v1/projects/…/content/…` share one origin. A deploy stores any parseable
  media type the uploader sends and the file is served back with it. The content headers (`nosniff`, `CSP: sandbox`,
  `Content-Disposition: attachment`, CORP) protect a *navigation* to the file; none of them stops a same-origin
  *subresource* load: `nosniff` passes a JavaScript or CSS type, the disposition is ignored for subresources, the
  response's own CSP does not govern its use as a script. So `script-src 'self'` and `style-src 'self'` restrict nothing an
  uploader with `deploy` on any repository cannot supply. `docs/security/file-transfer.md:62-69` calls this way "closed by
  the headers above"; that holds for documents only.
- **Trigger condition:** A user with deploy permission on a repository the victim can read, plus a separate markup
  injection into a page of the UI origin. None was found: Trusted Types, Angular's sanitiser and `html/template` stand in
  front.
- **Impact:** With any future HTML injection the CSP no longer prevents script execution in the UI origin.
- **Fix recommendation:** Refuse content responses requested as active subresources, and serve active types as bytes.
  ```go
  // content.Wrap / ServeItem
  switch r.Header.Get("Sec-Fetch-Dest") {
  case "script", "style", "worker", "sharedworker", "serviceworker", "embed", "object":
      // 403 problem
  }
  // and answer stored JavaScript/CSS/HTML/SVG types as application/octet-stream
  ```
  The structural fix is the separate content origin (R-ARCH-029, not built).
- **Regression test:** `internal/api/rawfiles` or `internal/api/edge`: store a file with a JavaScript media type, GET it
  with `Sec-Fetch-Dest: script`, expect a refusal or a non-script Content-Type; a second case for a stylesheet.
- **Dependencies:** none. The documentation sentence in `file-transfer.md` is corrected in the same change.

### SEC-003: The connect start is a state-changing GET guarded by `Sec-Fetch-Site` alone

- **Severity / CWE:** Low / CWE-352
- **Status:** Suspicion (the guard is as described; `Accounts.Start` and the callback's binding to the flow cookie were
  not traced again)
- **Module:** HTTP edge / login
- **Location:** `internal/api/login/connect.go:32-54` (`HandleConnectStart`, the check at line 39)
- **Description:** `GET /auth/connect/{provider}/start` starts linking a provider account to the signed-in user. The
  session cookie is `SameSite=Lax`, so it travels on top-level navigations. The handler refuses only `Sec-Fetch-Site:
  cross-site` or `same-site`; `none` and an absent header pass, and `none` is what a link opened from a mail client sends.
- **Trigger condition:** A signed-in user follows a link from outside the browser, or uses a client that sends no fetch
  metadata; a provider is configured.
- **Impact:** The flow starts without the user's intent. If the provider grants silently, the user's own provider
  account is linked. An attacker's account cannot be linked this way while the callback is bound to the flow cookie.
- **Fix recommendation:** Start the connect with a POST through the session's CSRF check, or require `Sec-Fetch-Site:
  same-origin` and refuse `none` and absent, as `session.SameOrigin` does.
- **Regression test:** `internal/api/login`: a start with a valid session and no `Sec-Fetch-Site`, and one with `none`,
  redirect with the failed outcome and set no flow cookie.
- **Dependencies:** none.

### SEC-004: An idempotent replay is answered for the principal, not the credential

- **Severity / CWE:** Info / CWE-863
- **Status:** Confirmed
- **Module:** HTTP edge / API
- **Location:** `internal/api/v1/idempotency.go:147-177` (`Do`), `:340-364` (`writeReplay`)
- **Description:** The row is keyed by `(principal ID, key)`. A replay needs the same method, route and canonical body and
  returns the stored status and body without running `op.Run`. A check that lives inside `Run` is not repeated, and
  another credential of the same principal (for example a token narrowed to another project) gets the stored answer.
  The shared authorization step runs first and secrets are not stored.
- **Trigger condition:** The same principal, who knows the key and the exact body, within `api.idempotency_retention`.
- **Impact:** At most a stale copy of an answer that principal already received, after a permission was withdrawn. No
  replay across principals.
- **Fix recommendation:** Keep every authorization decision in front of `Idempotency.Do`; add the credential (token ID
  or session ID) to the key.
- **Regression test:** `internal/api/v1`: create with key K through a session, replay with a token of the same user
  narrowed to another project, expect the route's authorization answer and not the replay.
- **Dependencies:** none.

### SEC-005: The compression backstop checks each write on its own once gzip has started

- **Severity / CWE:** Info / CWE-200
- **Status:** Suspicion (dormant: `writeJSON` writes once; no streaming JSON handler that returns a token was found)
- **Module:** HTTP edge
- **Location:** `internal/httpserver/compress.go:131-136`, `:153-156`
- **Description:** After the first buffer is flushed compressed, `HoldsSecret(p)` sees only the current chunk. A token
  split across two writes of an operation without `x-quader-secret` would be compressed (BREACH backstop not applied).
  H-3624 (`docs/security/api-edge.md:134`) covers the neighbouring gap, not this case.
- **Trigger condition:** A future handler that writes a JSON answer with a token in several writes.
- **Impact:** The secret-aware refusal to compress does not apply to that answer.
- **Fix recommendation:** Keep a tail of `token.Length-1` bytes across writes and scan tail plus chunk.
- **Regression test:** `internal/httpserver`: a handler writes a large JSON prefix and then a token in two writes; the
  compression is aborted.
- **Dependencies:** none.

### SEC-006: `identities:write` can link an OIDC identity to the local administrator and sign in as it

- **Severity / CWE:** High / CWE-269, CWE-863
- **Status:** Confirmed (by the module's reviewer; not verified: the effect of `sync_username` on the local
  administrator's principal name)
- **Module:** Authentication
- **Location:** `internal/api/v1/users_api.go:268-329` (`UpdateUser`, `patchIdentities`);
  `internal/auth/principal/manager.go:668-756` (`UpdateUser`, guard at 692, identity loop 711-726), `:763`
  (`patchIdentity`); `internal/auth/principal/guards.go:24` (`guardRoleHolder`);
  `internal/meta/postgres/queries/identity.sql:397-404` (`IdentityHoldsRole`);
  `internal/auth/principal/provisioner.go:151,159-166` (`SignIn`, `resolveUser`); `internal/auth/oidc/flow.go:245-253`;
  `internal/auth/session/store.go:123-131,238-252,277-287` (`keyUndeclared`, `entryFrom`, `Validate`);
  `internal/authz/decide.go:254` (`rolesOf`)
- **Description:** Q-AUTHZ-69 says a principal that holds a system role is changed only by a caller with `roles:write`,
  and the comment on `guardRoleHolder` names "an identity link on an administrator that the next login claims" as the
  threat. The guard asks `IdentityHoldsRole`, which reads only `authz_role_binding`. The local administrator
  (break-glass user) has no binding: `rolesOf` gives it `admin` by kind. So the guard passes for it.
  `Manager.UpdateUser` refuses the local administrator only for `external` (`manager.go:802`) and accepts `identities`
  with a `subject`, which links at once. At the next OIDC sign-in `resolveUser` returns the user of `(issuer, subject)`
  without checking `is_break_glass`; the callback writes an ordinary `oidc` session for that principal, and `entryFrom`
  sets `breakGlass` from the principal row, so the session has kind `break_glass` and every capability.
- **Trigger condition:** All of: `auth.break_glass.enabled: true` (the binary's default, `internal/config/login.go:397`;
  an empty `password_file` does not prevent it); no `auth.break_glass.security_keys` declared (with keys,
  `keyUndeclared` refuses the session); at least one OIDC provider; the caller holds `identities:write` without
  `roles:write` (the role `security-admin`, `internal/authz/roles.go:112-113`), by a session with recent authentication
  or a token whose scope carries the item; the caller controls an IdP subject not yet linked to a Quader user.
- **Impact:** Escalation from `security-admin` to full `admin`. The session has the normal OIDC timeouts, not the
  shorter break-glass ones, and survives a password rotation and `break-glass end-sessions`, because
  `EndBreakGlassSessions` ends only `auth_method = 'break_glass'` (`queries/login.sql:171-176`).
- **Fix recommendation:** Refuse at the write and defend at the read.
  ```go
  // manager.go, UpdateUser, after pr is loaded
  if pr[0].IsBreakGlass && (p.Identities != nil || p.Email != nil || p.DisplayName != nil) {
      return ErrBreakGlass
  }
  // session/store.go, entryFrom
  if r.IsBreakGlass != (r.AuthMethod == MethodBreakGlass) { return nil, errGone }
  ```
  Also refuse in `PGProvisioner.SignIn` when `pr.IsBreakGlass`, make `IdentityHoldsRole` true for the break-glass user,
  and consider a trigger on `user_identity` for it.
- **Regression test:** `internal/auth/principal`: a break-glass user and a `Caller` whose `RoleHolders` answers 403:
  `UpdateUser` with one identity carrying a subject fails and leaves no `user_identity` row; `SignIn` for an identity
  linked to the break-glass user is refused. `internal/auth/session`: a row with `auth_method = 'oidc'` on the
  break-glass principal makes `Validate` return `ErrInvalid`.
- **Dependencies:** none. H-17 and H-93 cover the password-only sign-in and the missing password file, not identity
  links.

### SEC-007: A local-administrator session opened with a security key is refused whenever the session cache is bypassed

- **Severity / CWE:** Low / CWE-665
- **Status:** Confirmed
- **Module:** Authentication
- **Location:** `internal/auth/session/store.go:457-465` (`copyForRequest`), `:336-357` (`peekLookup`, `lookup`),
  `:123-131` (`keyUndeclared`), `:285,324`
- **Description:** `copyForRequest` copies every field of an `entry` except `breakGlassKey`. `sharedFill` returns such a
  copy on every lookup that does not use the cache: when the freshness gate is closed (change log older than
  `auth.revocation_bound`) and on a `Peek` cache miss. `keyUndeclared` then sees a break-glass session with key `""`
  while keys are declared and answers `ErrInvalid`.
- **Trigger condition:** `auth.break_glass.security_keys` declared, a local-administrator session opened with a key, and
  the replica's change log stale. No attacker is needed.
- **Impact:** The recovery account cannot hold a session on a replica with a stale change log, in the hardened
  configuration: an availability flaw of the break-glass path exactly when it is needed. It fails closed. On this path
  `Credential.SecurityKey` is empty too.
- **Fix recommendation:** Add `breakGlassKey: e.breakGlassKey` to the literal in `copyForRequest`.
- **Regression test:** `internal/auth/session`: a store with one declared key, a `Fresh` that reports stale and a
  `fillHook` returning a break-glass entry with that key: `Validate` succeeds. A test that `copyForRequest` copies every
  field of `entry` (reflection over the struct).
- **Dependencies:** SEC-006 touches `entryFrom` in the same file.

### SEC-008: The failed-credential throttle counts an IPv6 client per address, not per /64

- **Severity / CWE:** Low / CWE-307
- **Status:** Confirmed
- **Module:** Authentication
- **Location:** `internal/auth/stage.go:540,564,763`; `internal/auth/grant.go:83`; `internal/auth/link.go:109`;
  `internal/auth/limiter.go:133` (`NewAddressThrottle`)
- **Description:** `auth.credential_failures` uses `addr.String()` as its bucket. `AddressBucket` in the same file folds
  an IPv6 address to its /64 for `auth.flow_starts`, with the stated reason that one host holds a whole /64. The failure
  throttle does not use it.
- **Trigger condition:** Any unauthenticated client with an IPv6 /64 that sends well-formed but unknown tokens, links or
  grants from changing source addresses.
- **Impact:** The throttle never engages for that client; each rejected credential costs one PostgreSQL lookup. Guessing
  stays infeasible (256-bit secrets); the gain is unbounded unauthenticated lookups, of the kind of H-328.
- **Fix recommendation:** Use `AddressBucket(addr.String())` at the six places, or build the bucket in one helper.
- **Regression test:** `internal/auth`: with a `LocalLimiter` of burst 2, the third rejected token from a third address
  of one /64 answers 429.
- **Dependencies:** none.

### SEC-009: No upper bound on the RSA modulus of a JWKS key

- **Severity / CWE:** Info / CWE-400
- **Status:** Suspicion (not verified whether the Go toolchain bounds this inside `crypto/rsa`)
- **Module:** Authentication
- **Location:** `internal/auth/jws/jwk.go:197-218` (`rsaKey`); `internal/auth/oidc/provider.go:36` (`maxDocument`)
- **Description:** `rsaKey` enforces at least 2048 bits and an exponent of at most 2^31, but no maximum modulus size; only
  the 1 MiB document bound limits it.
- **Trigger condition:** A configured identity provider or CI issuer that serves a hostile JWKS; both are
  administrator-configured.
- **Impact:** CPU per verification at most.
- **Fix recommendation:** Refuse `pub.N.BitLen() > 8192` with a reason of its own. Moot if RSA is removed under the
  crypto policy.
- **Regression test:** `internal/auth/jws`: a JWK with a 16384-bit modulus is ignored.
- **Dependencies:** the RSA decision of module 11.

### SEC-010: Self-explanation and the effective read ignore the exposure ceiling of the endpoint the request arrived on

- **Severity / CWE:** Low / CWE-200, CWE-863
- **Status:** Confirmed (code path traced; needs an endpoint with exposure rules that serves the management API)
- **Module:** Authorization core
- **Location:** `internal/authz/explain_service.go:117` (`Ownership.Explain`), `:178` (`explainSubject`), `:269`
  (`Subject.explained`), `:378` (`readsRepository`); `internal/authz/effective.go:157-160` (`mayReadEffective`);
  `internal/authz/ownership.go:1134` (`OwnedBy`)
- **Description:** `explained()` replaces the caller's `Endpoint` with the endpoint named in the request body, or with
  none. The "may the caller read this repository" gate of a self-explanation (`readsRepository`) is then evaluated without
  the ceiling of the endpoint the request came in on, so a repository that endpoint hides is answered as known, with
  class, format, level, sources and the ownership step. `mayReadEffective` returns early for `policies:read` and `OwnedBy`
  returns every row for `policies:read`, both without `ExposedOn`. `GetRepository` applies the ceiling even to
  configuration readers, so this is inconsistent with R-EP-013. Side effect: the 422 `unknown_endpoint` of
  `validateExplain` lets any signed-in caller test endpoint names.
- **Trigger condition:** Any authenticated non-CI caller on an endpoint with exposure rules asks `POST
  /api/v1/authz/explain` about itself with `endpoint` omitted; the repository is readable by its grants, role or the
  `internal` level. For `GET /api/v1/authz/effective` and `GET /api/v1/package-owners` the caller needs `policies:read`.
- **Impact:** Existence, class, format, level and the caller's own grant sources for repositories the endpoint is
  configured to hide; with the `internal` level, every internal repository. No artifact content.
- **Fix recommendation:** Decide the visibility gate on the request's subject and use the asked endpoint only for the
  trace.
  ```go
  // Explain
  if in.self && !in.full && (!o.e.readsRepository(idx, caller, repo) || !o.e.readsRepository(idx, sub, repo)) {
      // traceMissing
  }
  ```
  In `mayReadEffective` and `OwnedBy`, filter through `ExposedOn(idx, sub, keys)` before the `policies:read` shortcut.
- **Regression test:** `internal/authz` (beside `explain_service_test.go`): an index with an `ExposureCeiling` that
  exposes repository A only on endpoint `partner`; a subject with `Endpoint: "partner"` and a read grant on B explains
  itself for B with no endpoint and gets the missing-repository answer. The same for `Effective` with a `policies:read`
  holder.
- **Dependencies:** none.

### SEC-011: `identities:write` without `projects:write` reaches the role Owner of a project through a member group

- **Severity / CWE:** Low / CWE-269
- **Status:** Confirmed
- **Module:** Authorization core
- **Location:** `internal/auth/principal/guards.go:24` (`guardRoleHolder`); `internal/auth/principal/groups.go:498-573`
  (`PatchMembers`); `internal/meta/postgres/queries/identity.sql:397` (`IdentityHoldsRole`);
  `internal/authz/index.go:427` (`addProjects`); `api/openapi.yaml:4236` (`patchGroupMembers`)
- **Description:** A change to a group that carries a system role asks for `roles:write` in the transaction, and
  `permissions.md` gives the reason ("without it `identities:write` would reach every capability"). The guard reads
  `authz_role_binding` only. A group that is a member of a project with the role Owner is not guarded, so a holder of
  `identities:write` adds any user, itself included, to that group; the grant index then gives that user Owner (`roleOf`
  through `Groups`).
- **Trigger condition:** A session of a user with the role `security-admin` (holds `identities:write`, not
  `projects:write` or `repositories:write-config`), and a project whose Owner is a group that is not SCIM-managed.
- **Impact:** Owner administration of that project: members, repository configuration and deletion, project service
  accounts and their technical tokens, project CI mappings. This crosses the separation between `security-admin` and
  `projects:write` / `repositories:write-config`.
- **Fix recommendation:** Extend the guard: a membership change of a group that is a project member, or is named with
  `manage` in a project policy, requires `projects:write` or Owner of each such project, in the same transaction
  (`IdentityGroupProjects` already exists for the auto-join check).
- **Regression test:** `test/integration/identity` or `internal/auth/principal`: a caller with `identities:write` only
  patches the members of a group that is Owner of project `web` and gets 403 (after the pattern of
  `TestR_AUTHZ_011_IdentitiesWriteDoesNotReachTheRoles`, for a project role).
- **Dependencies:** SEC-006: the same guard (`guardRoleHolder` / `IdentityHoldsRole`) with the same blind spot; fix both
  in one change. Partly documented as H-394 (`docs/spec/authorization.md`), which names the identity provider's group
  controller, not a holder of `identities:write` alone.

### SEC-012: `AsProjectOwner` is never applied: an Owner can tell another project's service accounts from missing ones

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed
- **Module:** Authorization core
- **Location:** `internal/authz/validate.go:118` (`AsProjectOwner`, no production caller), `:552-600` (`projectRule`);
  `internal/api/v1/project_policies_api.go:195-197,273-278,322-327`; `internal/api/v1/authz_api.go:63-68`
  (`policyWriteOpts`), `:424` (`mayValidate`)
- **Description:** `permissions.md`, `delegated-administration.md` (lines 142-143) and `docs/developer/authorization.md`
  state that an Owner without a policies capability gets `unknown_principal` for another project's account
  (Q-AUTHZ-197). The handlers pass only `ShowsCIMappings()` and, for delegates, `AsDelegate`. For an Owner `rp.o.owner`
  stays empty, so `projectRule` answers 422 `principal_outside_project` for an existing foreign project account and
  `principal_outside_repository` for an existing foreign repository account, against `unknown_principal` for a missing
  name. The owner branch of `ownsPolicy` is dead for the same reason; no cross-project write follows, because the stored
  name is built from the path.
- **Trigger condition:** An Owner of any project (session or `admin: true` token) writes a project policy, or calls `POST
  /api/v1/authz/validate-policy` (no write, no audit event), with an entry `sa:<otherProject>/<name>` or
  `sa:<otherProject>/<repo>/<name>`.
- **Impact:** Confirms the existence of project keys, repository keys and service-account names of projects the caller
  cannot see.
- **Fix recommendation:** In the project policy handlers and in `ValidatePermissionPolicy`, mirror `delegateWriteOpts`:
  ```go
  if !holds(capPoliciesWrite) && owns { opts = append(opts, authz.AsProjectOwner(projectKey)) }
  ```
- **Regression test:** `test/integration/projects` (HTTP level; today only the service-level test
  `internal/authz/project_oracle_test.go` passes the option itself): the Owner of `a` validates and writes a policy
  naming `sa:b/existing` and `sa:b/missing`; both answer the same `unknown_principal`.
- **Dependencies:** none. The documents describe the defence as present; they stay correct once it is wired.

### SEC-013: `GET /api/v1/projects/{key}` looks the project up before the anonymous gate

- **Severity / CWE:** Low / CWE-204
- **Status:** Confirmed
- **Module:** Authorization core
- **Location:** `internal/api/v1/projects_api.go:521-536` (`GetProject`); `internal/project/store.go:186-193` (`load`);
  `internal/api/v1/repositories_api.go:81` (`anonymousGate`)
- **Description:** `svc.Get` runs first and answers 404 for a missing key. `anonymousGate` runs only when the project
  exists and answers 401 while nothing is public. `ListProjects`, `GetRepository` and `BatchGetRepositories` run the gate
  first.
- **Trigger condition:** A request without a credential on an endpoint with `auth.anonymous: true` while no repository's
  artifacts are `public`.
- **Impact:** An unauthenticated caller enumerates project keys (404 missing, 401 existing).
- **Fix recommendation:** Call `s.anonymousGate` and `s.sight` before `svc.Get`, as `ListProjects` does.
- **Regression test:** `internal/api/v1` (projects API tests): anonymous principal, `PublicContent` false; `GET` for an
  existing and for a missing key both answer 401.
- **Dependencies:** none.

### SEC-014: A stored default level `public` is not checked against `public_not_allowed` on create

- **Severity / CWE:** Low / CWE-276
- **Status:** Confirmed for the code path; the impact depends on configuration (not verified: whether a further
  anonymous endpoint beside a closed default endpoint is a supported configuration)
- **Module:** Authorization core
- **Location:** `internal/project/visibility.go:37-39` (`chosenLevel`); `internal/repository/visibility.go:60,104-108`
  (`levelChoice.decide`)
- **Description:** `chosenLevel` returns `rules.Default` for an unnamed level before the `publicAvailable()` check. In
  `decide`, `opensPublic` compares with a baseline that on a create is `Lower(default, projectLevel)`; with both
  `public`, a new repository is stored `public`, named or unnamed, without 409 and without the recent-authentication
  gate. `visibility.Update` refuses a default that becomes public while public is unavailable, but nothing re-checks a
  default that was already public.
- **Trigger condition:** The default level was set to `public` while the default endpoint allowed anonymous requests;
  the operator later sets `endpoints.default.auth.anonymous: false`. A holder of `projects:write` then creates a project
  without naming a level, and an Owner creates repositories in it.
- **Impact:** New projects and repositories are stored `public` although `visibility.md` (line 108) says no level can be
  set to `public` in that state. They are readable anonymously on any further endpoint with `auth.anonymous: true`, and
  at once when the default endpoint is opened again.
- **Fix recommendation:** In `chosenLevel`, lower or refuse the default when it is public and `!publicAvailable()`. In
  `decide`, on a create test `o.out.* == Public && !lc.publicOK` regardless of the baseline.
- **Regression test:** `internal/project` and `internal/repository` (unit): rules with `Default: public`,
  `PublicAvailable` false; a create without a level does not store `public`.
- **Dependencies:** none. H-885 and H-1001 are adjacent, not this.

### SEC-015: Fail-open defaults on states that are unreachable today

- **Severity / CWE:** Info / CWE-636
- **Status:** Suspicion (the code is as described; no reachable path found)
- **Module:** Authorization core
- **Location:** `internal/authz/visibility.go:73-81` (`Subject.Internal`); `internal/authz/index.go:508-511`
  (`addRepositories`); `internal/authz/populate.go:27-35` (`populateAction`)
- **Description:** (a) A subject of kind CI with `CI == nil` falls through to `return kindOf(s) != kindBastion` and is
  internal. Token validation rejects a CI token without a bundle (`decodeCIContext`), so this only bites if another
  constructor of a CI subject appears. (b) A repository whose stored configuration does not parse is closed for
  `packageOwnership` and `unlisted`, but `cacheFillAction` reads as empty (populate by `read`), `hideExistence` as
  `inherit` and `disabled` as false.
- **Trigger condition:** None known; (b) needs a corrupt `repositories.config` row.
- **Impact:** An `internal` read for an unbundled CI subject; a cache fill by readers on a frozen mirror whose document
  is unreadable.
- **Fix recommendation:**
  ```go
  if kindOf(s) == kindCI { return s.CI != nil && s.ciInternal() }
  ```
  In the `!ok` branch also set `info.cacheFill` to a value `populateAction` refuses and `info.hide = "true"`.
- **Regression test:** `internal/authz`: `Subject{Kind: KindCI}.Internal()` is false; `BuildIndex` with an unparsable
  config row refuses populate.
- **Dependencies:** none.

### SEC-016: A project Owner resolves names of other projects' technical tokens and CI projects through a limit rule's `who`

- **Severity / CWE:** Medium / CWE-639, CWE-200
- **Status:** Confirmed
- **Module:** Management API, files a to m
- **Location:** `internal/api/v1/limits_api.go:468-486` (`whoOf`, branches `technicalToken` and `ciProject`), `:536-546`
  (`whoRep`), `:764-771` (`ruleBody` to `s.names`); `internal/api/v1/limits_names.go` (`nameRefs.rule`, `names`);
  `internal/limits/store/names.go:74-108` (`Names`); `internal/meta/postgres/queries/limits.sql:187-193`
  (`LimitTechnicalTokenNames`), `:207-220` (`LimitCIProjects`)
- **Description:** The project- and repository-scoped limit-assignment operations are declared `permission:
  limits:read|write` with `projectRole: owner`. On a write, `whoOf` accepts any UUID as `technicalToken` and any `issuer`
  + `projectId` pair as `ciProject`, without checking that the subject belongs to, or was ever seen at, the addressed
  project. The rule's representation then resolves the reference with unscoped queries: it returns the token's `name`
  and `account` (`sa:<service account>`, which carries the owning project and repository key), and for a CI project the
  `projectPath` of the newest issuance. The suggestion endpoint shows the intended boundary: `SuggestLimitSubjects`
  (`internal/api/v1/usage_api.go`, Q-LIM-50) narrows an Owner to its own project's tokens and to CI projects that
  downloaded from its repositories. The rule write goes around that. The `user` branch has the same shape (404 against
  success on a user name, `displayName` returned), and the `ciProject` branch answers 404 "No CI issuer has this name",
  so issuer names can be probed too.
- **Trigger condition:** A caller who is Owner of any one project (no instance capability) creates or replaces a
  project- or repository-place assignment in their own project and reads the answer. For technical tokens the caller
  must know the token's UUID; for CI projects an issuer name and the CI system's project id, which is a small sequential
  integer on common CI systems.
- **Impact:** Cross-project disclosure of service-account and token names, with the project and repository keys of
  repositories the caller cannot see (hidden ones included), and of the external repository paths of every CI project
  that ever exchanged a token at the instance.
- **Fix recommendation:** For a caller without `limits:read`/`limits:write`, resolve `who` only inside the addressed
  project, with the narrowing `SuggestLimitSubjects` uses; otherwise answer the 404 of a name nobody holds.
  ```go
  // whoOf
  if !instanceReader && !s.subjectOfProject(ctx, l, place.Project, kind, ref) { return notFoundWho() }
  ```
  `whoRep` leaves `name`, `account` and `projectPath` out for a reference outside the project.
- **Regression test:** `internal/api/v1`: a project Owner posts an assignment naming (a) a technical token of another
  project and (b) an issuer and project id with issuances only for another project, and gets 404 (or a rule whose `who`
  carries no name, account or path). The same call with `limits:write` still resolves.
- **Dependencies:** none. `docs/security/usage-and-limits.md:105-109` describes the boundary for the explanation
  endpoint only.

### SEC-017: The cleanup-run report CSV is written without the formula protection the other exports use

- **Severity / CWE:** Low / CWE-1236
- **Status:** Confirmed
- **Module:** Management API, files a to m
- **Location:** `internal/api/v1/cleanup_api.go:934-950` (`GetCleanupRunReport`); `internal/cleanup/run.go:1271-1299`
  (`Service.Report`); the helper that is not applied: `csvSafe`, `internal/api/v1/audit_api.go:533`
- **Description:** `Report` writes `repository, package, version, path, message, reasons` of every run item straight
  into `encoding/csv`. The audit, usage and vulnerability exports pass every text cell through `csvSafe`; this one does
  not. `CheckItemPath` (`internal/api/v1/path.go:37-80`) allows a path or segment that starts with `=`, `+`, `-` or `@`,
  and package and version names are client-chosen too.
- **Trigger condition:** Anyone with `deploy` on a repository that a cleanup rule covers uploads an item whose path,
  package or version starts with a formula character; a repository manager or an administrator later downloads `GET
  /api/v1/cleanup-runs/{runId}/report` and opens it in a spreadsheet.
- **Impact:** Formula execution or data exfiltration in the spreadsheet of a higher-privileged reader, after the
  spreadsheet's prompts.
- **Fix recommendation:** Move `csvSafe` to a shared place and apply it to every text cell of the report's writer.
- **Regression test:** `internal/api/v1`: a run with an item whose path is `=x/y` and whose package starts with `@`; the
  report's cells start with an apostrophe.
- **Dependencies:** none. R-STOR-042 (`docs/spec/storage.md:7529`) specifies the CSV without the protection and is
  updated in the same change.

### SEC-018: `GET /api/v1/malware/finds?repository=` tells any signed-in caller whether a repository exists

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed
- **Module:** Management API, files a to m
- **Location:** `internal/api/v1/malware_api.go:350-365` (`malwareFindsQuery`)
- **Description:** The operation is `authenticated: true`. The `repository` filter is resolved with `m.Repos.ByName` on
  the unauthorized snapshot before any decision. A missing repository answers 400 "names no repository"; an existing one
  the caller cannot read answers 200 with an empty page, because the read scope filters later. That distinguishes hidden
  repositories from missing ones, which R-AUTHZ-016 forbids elsewhere (`hiddenOr`).
- **Trigger condition:** Any authenticated caller, no grant needed.
- **Impact:** Enumeration of project and repository keys, hidden ones included.
- **Fix recommendation:** Decide read on the named repository first and answer the same empty page (or the same 404) for
  a missing and an unreadable repository.
- **Regression test:** `internal/api/v1`: a caller without any grant asks once with a hidden existing repository and once
  with a missing one; status and body are identical.
- **Dependencies:** none. Same class as SEC-012 and SEC-013.

### SEC-019: A single Ansible import task of a virtual repository's deployment target is read without `read` on the target

- **Severity / CWE:** Low / CWE-639
- **Status:** Confirmed
- **Module:** Management API, files a to m
- **Location:** `internal/api/v1/ansible_upload.go:14-28` (`GetAnsibleImportTask`); `internal/api/v1/ansible_api.go:46-71`
  (`ansibleTarget`); the sibling with the check: `internal/api/v1/ansible_tasks.go:58-66` (`ListAnsibleImportTasks` to
  `readsRepository`)
- **Description:** The declaration decides `read` on the virtual repository of the path. The handler swaps it for its
  deployment target and loads the task by id from the target, with no decision on the target. The list operation does
  decide it.
- **Trigger condition:** A reader of the virtual repository who does not read the target and knows a task's random UUID.
- **Impact:** Namespace, name, version, creator and error messages of an import into a repository the caller cannot
  read. The UUID requirement makes this mostly theoretical.
- **Fix recommendation:** Call `s.readsRepository(ctx, repo.Name)` in `GetAnsibleImportTask` when the target differs from
  the path's repository; answer 404 otherwise.
- **Regression test:** `internal/api/v1`, beside
  `TestR_ANS_009_TheImportTasksOfADeploymentTargetNeedReadOnTheTarget`: the single task answers 404 to a reader of the
  virtual repository alone.
- **Dependencies:** none. Accepted without an H-id in `docs/security/ansible.md:113-117` ("the single task through it is
  guarded by its random id"); that sentence goes with the fix.

### SEC-020: Principal names are shown to every reader, anonymous readers of a public repository included

- **Severity / CWE:** Low / CWE-359
- **Status:** Confirmed for the code path; whether it is intended is partly specified (`lastDownloader` with permission
  `read` is in `docs/spec/storage.md:2437-2438`): an owner's decision
- **Module:** Management API, files a to m
- **Location:** `internal/api/v1/items_api.go:279-311` (`GetItemStats`, `lastDownloader`);
  `internal/api/v1/claims_api.go:41-71` (`GetRepositoryClaims` to `reservationRep`: `Owner`, `Display`, `AddedBy`)
- **Description:** Both operations are declared `action: read`, and `read` on a public repository includes the anonymous
  caller. The stats answer names the last downloader's principal (`user:…`, `ci:…`); the claims answer names the owners
  of a reservation and who added them.
- **Trigger condition:** Any reader; no credential on a public repository.
- **Impact:** Account names and CI project names for targeting, and who fetched which artifact last.
- **Fix recommendation:** Return `lastDownloader` and a reservation's `owners`/`addedBy` only to a caller that holds
  `manage` (or the metadata capability) on the repository, or at least not to the anonymous subject.
- **Regression test:** `internal/api/v1`: an anonymous read of the stats and claims of a public repository carries no
  principal name.
- **Dependencies:** none. Changes the spec (R-STOR item stats).

### SEC-021: A job is visible to every credential of the principal that started it, whatever that credential's scope

- **Severity / CWE:** Info / CWE-863
- **Status:** Suspicion (not traced: what each job kind puts into `result` and `error`)
- **Module:** Management API, files a to m
- **Location:** `internal/api/v1/jobs_api.go:124-133` (`visibleJobs`), `:239-255` (`readableJob`)
- **Description:** Visibility is `created_by == callerID`. A token narrowed to one repository lists and reads the jobs the
  same user started elsewhere, with their `result` and `error` JSON. Cancel does refuse a narrowed credential.
- **Trigger condition:** The holder of a narrowed token of a user who started jobs in repositories outside the token's
  scope.
- **Impact:** Names and outcomes of the user's other jobs (copy, move, cleanup).
- **Fix recommendation:** For a narrowed credential, show a job only if its target repository lies inside the token's
  scope, as `narrowedToken` already does for cancel.
- **Regression test:** `internal/api/v1`: a token scoped to repository A answers 404 for the same user's copy job in
  repository B.
- **Dependencies:** none. Same class as SEC-004 (principal instead of credential).

### SEC-022: A project Owner enumerates users and technical tokens through the project's usage subject detail

- **Severity / CWE:** Low / CWE-203, CWE-639
- **Status:** Confirmed
- **Module:** Management API, files n to z
- **Location:** `internal/api/v1/usage_api.go:1374-1385` (`GetProjectUsageSubject`), `:1394-1414` (`subjectDetail`, the
  last parameter is an ignored `_ bool`), `:282-329` (`subjectOfParam`, 404 "No user has this name." at 294), `:1162-1204`
  (`detail`); `internal/api/v1/limits_names.go:69-96` (`subjectRep`)
- **Description:** The operation is declared `permission: usage:read, project: path.projectKey, projectRole: owner`.
  `subjectOfParam` resolves `user/<name>` or `technicalToken/<id>` against the whole installation. `detail` then answers
  200 with the subject's representation even when the subject never used the project: username and display name, or for
  a technical token its name, `sa:<account>` and level. The sibling `ExplainLimits` closes exactly this with
  `ownerSeesSubject`/`ownerUnseenSubject` (`usage_api.go:483-512`); the detail endpoint has no such bound. Budgets are not
  leaked, because `budgetKeys` returns nothing without places in scope.
- **Trigger condition:** A caller who is Owner of any one project, without `identities:read` or `usage:read`, asks the
  project route for a subject that has no usage in that project.
- **Impact:** 404 against 200 tells which usernames exist and returns their display names; for technical tokens the
  token name and owning account. Contradicts the R-LIM-034 bound that an Owner's detail holds only the project's data.
- **Fix recommendation:** In `GetProjectUsageSubject`, call `s.ownerSeesSubject(ctx, l, projectKey, subj)` after
  `subjectOfParam` when the caller does not hold `usage:read`; map the unknown-name 404 of `subjectOfParam` to
  `ownerUnseenSubject()` on that path, and replace the dead `_ bool` parameter by that decision.
- **Regression test:** `internal/api/v1`, beside `TestR_LIM_035_AnOwnersExplanationTellsNoRoleOfAnotherUser`: an Owner
  of project A requests `/projects/A/usage/subjects/user/<existing user without usage in A>` and `/user/<unknown>`; both
  return the same 404 body.
- **Dependencies:** SEC-016: the same boundary (Q-LIM-50, R-LIM-034) missed on a second route of the same file family;
  one helper for both.

### SEC-023: Trash restore and permanent delete name the hidden repository of any trash entry

- **Severity / CWE:** Low / CWE-209, CWE-203
- **Status:** Confirmed
- **Module:** Management API, files n to z
- **Location:** `internal/files/trash.go:309-329` (`decideTrash`, message at 323-324), `:332-363` (`decideRemoval`,
  message at 358-359), `:296-304` (`planTrash`); `internal/items/restore.go:90-114` (`PlanTrash`, no caller filter);
  `internal/api/v1/trash_api.go:188` (`RestoreTrash`), `:271` (`DeleteTrashItems`), `:238-265` (`trashSelection`)
- **Description:** `restoreTrash` and `deleteTrashItems` are declared `authenticated: true`. The selection (integer `ids`
  or an `operationId`) is planned over all repositories before any decision. A refused path answers 403 "The action … is
  not permitted on every entry the request names in <project>/<repo>.", while an id that matches nothing answers 404.
- **Trigger condition:** Any signed-in user without rights on the repository sends a restore or permanent-delete request
  naming trash entry ids, which are sequential integers.
- **Impact:** The caller learns project and repository names of private repositories that currently hold trash, and
  which entry ids exist. Nothing is restored or deleted.
- **Fix recommendation:** Before deciding, drop the units whose repository the caller may not see, with the existing
  `trashVisible` rule; answer the "nothing matches" 404 if none remain. Name the repository in the 403 only when the
  caller can read it.
- **Regression test:** `internal/files` (trash tests): a caller with no right on repository `p/hidden` restores an
  existing trash id of it and gets the same 404 as for an unknown id, with no repository name in the body.
- **Dependencies:** none.

### SEC-024: List filters tell whether a hidden repository or project exists

- **Severity / CWE:** Low / CWE-203
- **Status:** Confirmed
- **Module:** Management API, files n to z
- **Location:** `internal/api/v1/signatures_findings.go:77-82`; `internal/api/v1/signatures_gate_lists.go:78-82`;
  `internal/api/v1/signatures_gate_releases.go:97-101`; `internal/api/v1/usage_api.go:145-163` (`placeParam`) with
  `:186-191` (`ListLimitBlocks`)
- **Description:** The three signature lists are `authenticated: true` and resolve `repository=<project>/<key>` with
  `Repos.ByName` before any decision. An unknown name answers 400 "names no repository"; an existing repository the
  caller cannot read answers 200 with an empty list. `ListLimitBlocks` resolves `place=project:<key>` or
  `repository:<p>/<k>` before the ownership check, so a foreign Owner gets 404 for an unknown place and 403 for an
  existing one. The vulnerability lists do this correctly: `findingRepos` (`vulnerabilities_api.go:213-242`) expands
  names through the caller's scope and tells nothing.
- **Trigger condition:** Any signed-in user (signature lists), or an Owner of any project (`ListLimitBlocks`), probing
  names.
- **Impact:** The existence of private projects and repositories can be confirmed by name.
- **Fix recommendation:** Resolve the filter through the caller's scope as `findingRepos` does, so an unknown or
  unreadable name yields an empty filter and an empty 200. In `ListLimitBlocks`, check `owns(project)` on the key from
  the request first and answer the same 403 for unknown and foreign.
- **Regression test:** `internal/api/v1`: for each list, the answer for `repository=p/unknown` and for
  `repository=p/private` as a user without access is identical in status and body.
- **Dependencies:** SEC-018 is the same pattern in `malware_api.go:358`; fix all four lists with one shared resolver.

### SEC-025: Trust anchors, outbound proxies, repository signing keys and support bundles need no recent authentication

- **Severity / CWE:** Low / CWE-306
- **Status:** Confirmed for the declarations; whether the omission is intended was not found documented
- **Module:** Management API, files n to z
- **Location:** `internal/api/v1/openapi.yaml`, the operations `createSignatureAnchor`, `updateSignatureAnchor`,
  `deleteSignatureAnchor`, `createProjectSignatureAnchor` (with update and delete), `createSignatureBlock`,
  `deleteSignatureBlock`, `createOutboundProxy`, `updateOutboundProxy`, `deleteOutboundProxy`, `createNextSigningKey`,
  `promoteSigningKey`, `createTerraformSigningKey`, `putLogLevelOverride`, `createSupportBundle`,
  `downloadSupportBundle`; handlers in `internal/api/v1/signatures_api.go:415-760`, `outbound_proxies_api.go`,
  `signing_keys.go:92-124`, `system_support_bundles_api.go`
- **Description:** R-API-007 (`docs/spec/api-and-ui.md:350`) requires recent authentication so that a stolen or
  forgotten session cannot widen trust. `updateSignatureSettings` and all signing-identity operations carry
  `x-quader-recent-auth: true`; the operations above do not. A trust anchor decides which signer counts as verified and
  passes the gate; an outbound proxy decides which host carries all upstream traffic; a support bundle collects logs,
  configuration and profiles.
- **Trigger condition:** A hijacked or unattended browser session of an administrator or security administrator
  (anchors, blocks), an administrator (proxies, bundles) or a repository manager (repository signing keys).
- **Impact:** Persistent trust changes without the identity provider's round trip: an attacker's anchor makes the
  attacker's signatures verified, a proxy entry routes upstream traffic through an attacker's host.
- **Fix recommendation:** Add `x-quader-recent-auth: true` to the anchor, block and outbound-proxy writes, the
  repository signing-key create, import and promote operations, and the support bundle create and download; extend the
  R-API-007 table in the same change.
- **Regression test:** `internal/api/v1` (the test that checks the document's marks against the R-API-007 table): each
  listed operation answers 401 `reauthentication_required` for a session older than the window.
- **Dependencies:** none.

### SEC-026: RSA keys are generated and accepted against the owner's "no RSA, post-quantum where possible" policy

- **Severity / CWE:** Low (policy) / CWE-327
- **Status:** Confirmed
- **Module:** Management API, files n to z (the keys behind the signing API)
- **Location:** `internal/signing/keytype.go:23-25,35,152-153`; `internal/repokeys/rsa.go:26-35,63`;
  `internal/openpgp/secret.go:24-31`; `internal/formatdata/terraform/keys.go:71`; reached from
  `internal/api/v1/signing_api.go:164-203,225`, `signing_keys.go:92-124`, `terraform_keys.go:163`
- **Description:** The installation's signing identity offers RSA 3072 for a generated key and accepts imported RSA
  2048/3072/4096, signing PKCS #1 v1.5 with SHA-256. A Terraform repository's signing key is always RSA 3072 (the code
  gives compatibility with Terraform ≤ 1.5 as the reason, Q-TF-9). An apk repository key is RSA 4096 generated, 2048 to
  8192 imported (abuild's format). No post-quantum algorithm exists in the code read. The defaults elsewhere are ECDSA
  P-256 and Ed25519.
- **Trigger condition:** A holder of `security-settings:write` choosing RSA for the identity; any repository manager
  creating a Terraform or apk signing key (no choice offered).
- **Impact:** No break today. A deviation from the stated policy; 2048-bit imports sit at the lower edge.
- **Fix recommendation:** Remove `KeyRSA3072` from `RequestKeyTypes` and `rsa-2048` from `KeyTypes`. Record the two
  protocol-forced cases (Terraform, apk) as explicit exceptions in the security documentation, or decide them
  otherwise.
- **Regression test:** `internal/signing`: `RequestKeyTypes()` contains no RSA type; importing a 2048-bit RSA identity
  is refused.
- **Dependencies:** module 11 (cryptography) consolidates every RSA use and may replace this finding by a set of its
  own; the inventory rows are below.

### SEC-027: A setup link can place the token placeholder into a command argument

- **Severity / CWE:** Info / CWE-74
- **Status:** Suspicion (the server-side acceptance was read; the browser flow from link to minted token was not
  traced)
- **Module:** Management API, files n to z
- **Location:** `internal/api/v1/packages_api.go:1029-1470` (`GetClientSetup`, `setupValues`);
  `internal/api/v1/setup_snippets.go` (`holdsTokenShape`); `web/src/app/features/setup/client-setup.ts:44-48`
- **Description:** Request values such as `version` and `scope` are bounded and shell-quoted, but may contain the literal
  `{{token}}`. The browser replaces every occurrence of that placeholder in the snippet with the freshly minted token
  (`content.split(TOKEN_PLACEHOLDER).join(token)`).
- **Trigger condition:** A user opens a crafted setup link, mints a token there and runs the shown command against a
  remote repository.
- **Impact:** The token could travel as a tag or version to an upstream. No server-side injection.
- **Fix recommendation:** Refuse `{{` in `setupValues`, or substitute the token only at the template's own placeholder
  position.
- **Regression test:** `internal/api/v1`: `GetClientSetup` with `version={{token}}` answers 400.
- **Dependencies:** module 17 (web UI) reads the browser side.

### SEC-028: A Hugging Face LFS batch mints an unbounded number of signed part URLs in memory

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed (memory and call counts are estimates from the code's bounds and the default configuration)
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/lfs.go:122` (`readBatch`), `:155` (`lfsBatch`), `:273-314` (`batch.entry`,
  the loop `for i := int64(1); i <= n; i++`); `internal/formathost/uploads.go:340` (`sessions.PartSize`);
  `internal/formathost/grants.go:120` (`hostUploadGrants.URL`)
- **Description:** A batch is bounded only by 1 MiB of body and 1,000 objects. Each object's size is accepted up to the
  session bound, and quota is checked per object, never across the batch. For every object larger than one part, `entry`
  mints one HMAC-signed URL per part into `upload.Header`. At the defaults (`storage.uploads.max_size` 150 GiB,
  `part_size` 16 MiB) that is 9,600 URLs per object, about 9.6 million for one batch. All of them sit in `out` and are
  copied again by `json.Marshal` before a byte is written. Nothing is charged to `workmem`, nothing is streamed, and no
  session exists yet, so `max_open_sessions` and `max_staged_bytes` do not apply.
- **Trigger condition:** An authenticated principal with `deploy` on one existing model of a local Hugging Face
  repository (or a virtual one with a local deployment target). The repository's upload limit and quota admit large
  single objects, which the defaults do. One request is enough; nothing is uploaded.
- **Impact:** Several GiB of heap and millions of HMAC computations per request; a few parallel requests can get a
  replica killed for memory, taking every format on it down.
- **Fix recommendation:** Bound the total parts per batch before minting and answer objects beyond the budget with a
  per-object error.
  ```go
  total += partCount(size, chunk)
  if total > maxBatchParts { e.Error = &lfsError{Code: 413 /* … */} } // maxBatchParts around 20,000
  ```
  Also deduplicate OIDs, charge the answer to `workmem`, and add the bound to R-HF-038's table.
- **Regression test:** `internal/formats/huggingface`, with the kit's memory host and a counting `UploadGrants`: a batch
  of 1,000 objects at the session bound makes at most `maxBatchParts` + 1,000 `URL` calls and the answer stays under a
  fixed byte bound. Milliseconds, no payload.
- **Dependencies:** none. R-HF-038 lists only "1,000 objects, 1 MiB of body".

### SEC-029: An Ollama model-list push multiplies its children without a closure bound

- **Severity / CWE:** Medium / CWE-400, CWE-770
- **Status:** Confirmed (sizes are estimates from the code's bounds)
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/ollama/manifest.go:39` (`MaxDescriptors`), `:194` (`readList`);
  `internal/formats/ollama/handlers_manifest.go:340` (`readChildren`), `:380` (`checkReferences`);
  `internal/formats/ollama/hooks.go:153-161`; `internal/formatdata/ollama/store.go` (`ExistingItems`); the contrast:
  `internal/formats/ollama/copy.go:25` (`maxClosureManifests`)
- **Description:** `MaxDescriptors = 1024` bounds a list's children and a model's layers separately, and `readList`
  accepts the same child digest repeatedly. For each child entry, `readChildren` does a `Stat`, an `Open`, a read of up
  to 4 MiB and a `Parse`, with no `workmem` charge (OCI's `parseCharged` has one), and keeps all parsed children.
  `checkReferences` then builds one path per child plus one per blob of every child, without deduplication: up to about
  1.05 million paths. That array goes to PostgreSQL as `path = ANY($paths)` twice: once before the transaction and once
  in the commit hook under the package lock with `FOR SHARE`. The hook then calls `PutManifest` once per child entry. A
  copy of the same closure is capped at 4,096 manifests; a push is not.
- **Trigger condition:** An authenticated principal with `deploy` on one name of a local Ollama repository (or a virtual
  one with a deploy target). Preparation is cheap (about a thousand tiny blobs and one child manifest naming them); then
  one list manifest of well under 4 MiB that names that child 1,024 times, repeatable in parallel.
- **Impact:** Per request about 1,000 object reads and parses, hundreds of MiB of heap, two SQL array queries of a
  million elements (one holding row locks and the package lock inside the commit transaction) and 1,024 manifest
  upserts: replica memory and database capacity exhausted, other writers of the name blocked.
- **Fix recommendation:** In `readList`, refuse a repeated child digest. In `checkReferences`, deduplicate by digest and
  bound the closure on the order of `maxClosureManifests`. Charge `readChildren` to `workmem` as OCI does, and write each
  distinct child once in the hook.
- **Regression test:** `internal/formats/ollama`: `Parse` of a list naming one digest twice is refused; a kit push of a
  list whose children's blobs exceed the closure bound is refused before `ExistingItems` is asked (counting store fake).
  Bytes of data, milliseconds.
- **Dependencies:** none. R-OLL-004 states only "at most 1,024 layers or children". Same class as SEC-028.

### SEC-030: Ollama mount and "held" answers are not held to the registry token's grant

- **Severity / CWE:** Low / CWE-863
- **Status:** Confirmed
- **Module:** Registry formats and uploads
- **Location:** `internal/app/wire_registry.go:65` (`MountRoute: ociUploadStart, MountSource: ociformat.MountSource`);
  `internal/api/registry/enforce.go:323` (`mountScope`), `:365` (`withoutUnreadableMount`);
  `internal/formats/ollama/push.go:172` (`handleHeld`), `:202` (`linkBlob`), `:248` (`handleMount`)
- **Description:** Q-OCI-102 puts the check "the registry token carries `pull` on the mount source" at the enforcement
  point, because a format cannot see the token's grant. The enforcer has exactly one `MountRoute`, wired to
  `oci.upload.start`. Ollama's `POST <name>/blobs/uploads/?mount=&from=` also runs behind the enforcer (through
  `BoundRegistryRoutes`), but it is another route, so nothing is stripped and no pull scope is added to the challenge.
  `handleMount` then links the blob from the other name on the principal's permissions alone. `handleHeld` likewise
  answers 201 or 202 on the principal's read of the name, not the token's.
- **Trigger condition:** A request carrying a registry token (the normal Ollama client credential) whose grant is `push`
  on name A only, while the principal behind it may read name B of the same repository; or `push` without `pull` on A
  for the held answer.
- **Impact:** The token's grant is not a ceiling here: its holder links B's blob into A and pulls it through A, and
  learns by 201 against 202 whether B (or A) holds a digest. Limited to what the underlying principal may read; no
  escalation across principals.
- **Fix recommendation:** Make the mount check per route instead of single-valued (for example `MountSources
  map[string]func(from string, bound qname.Repo) (…)`) and register an Ollama source built on `FoldName(from)` against
  the bound repository. For the bodyless `?digest=` form, apply `Enforcer.Also(…, registrytoken.Pull)` on the same name
  before the handler may answer 201.
- **Regression test:** `internal/api/registry` (the registrytest walk): a token with only `push` on A sends an Ollama
  mount from B; the handler sees the request without `mount`/`from` and the challenge names `pull` on B. The same row in
  the enforcement-point table test of `internal/formats/ollama`.
- **Dependencies:** none. `docs/security/oci-uploads.md` describes the check for OCI only.

### SEC-031: A Xet shard can expand a small upload into files up to the session bound

- **Severity / CWE:** Low / CWE-409
- **Status:** Suspicion (not verified: whether `xet.ReadShard`/`WriteSegment` in `internal/formats/huggingface/xet`
  already refuse repeated ranges; the compression ratio a xorb can reach; whether `xorbReloads` limits repeats within a
  cached xorb, it appears to bound reloads only)
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/huggingface/xet_write.go:192` (`shard`), `:274` (`reassemble`), `:372`
  (`xorbCache.writeFile`)
- **Description:** A shard's file is the concatenation of its segments, and `writeFile` writes each segment from a cached
  xorb with no check that segments do not repeat the same chunk range. A file's size is the sum of its segments,
  admitted by `Hold` against the session bound and the quota. A small shard plus one highly compressible xorb can
  therefore make one request decompress, hash and write up to the session bound to object storage, for several files
  per shard.
- **Trigger condition:** A principal with `deploy` on a model of a local Hugging Face repository holding a Xet write
  token; default upload bounds.
- **Impact:** Server CPU, storage I/O and staging space far above the bytes the client sent, in one long request;
  `max_staged_bytes` can be filled for other uploaders of the instance. The stored result is charged to the repository's
  quota.
- **Fix recommendation:** Bound the expansion per shard: refuse when the sum of file sizes exceeds a small multiple of
  the uncompressed size of the xorbs it names, or cap repeats of one chunk range.
- **Regression test:** `internal/formats/huggingface`: a kilobyte xorb and a shard repeating one segment past the ratio
  end in 400 and no assembled session.
- **Dependencies:** none. H-3521 and H-3637 (`docs/spec/formats/huggingface.md`) cover double staging and reload
  bounds, not this expansion. Same class as SEC-028.

### SEC-032: The Ollama signed token request ignores the realm's scheme

- **Severity / CWE:** Info / CWE-319
- **Status:** Suspicion (not verified: whether the engine's host rule in `internal/proxy` already refuses the scheme
  change before sending; module 9)
- **Module:** Registry formats and uploads
- **Location:** `internal/formats/ollama/remotekey.go:128` (`sameHost`), `:170` (`TokenRequest`)
- **Description:** The realm of an upstream's Bearer challenge must be on the upstream's host and port, but `sameHost`
  does not compare schemes. An `https` upstream may name an `http://` realm on the same host with an explicit port, and
  the request signed with the remote's key would be sent in clear text.
- **Trigger condition:** The configured upstream itself, or whoever controls its challenge, answers with an `http`
  realm; an observer on the path between Quader and that host.
- **Impact:** A signed token request (bound to nonce and timestamp) could be observed and replayed for a short-lived
  upstream token of the remote's identity. The private key is not exposed.
- **Fix recommendation:**
  ```go
  if rc.Upstream.Scheme == "https" && realm.Scheme != "https" { return authFailed(/* … */) }
  ```
- **Regression test:** `internal/formats/ollama`: `TokenRequest` with an `https` upstream and an `http://host:443/token`
  realm returns `upstream_auth_failed`.
- **Dependencies:** none.

### SEC-033: The PyPI upload form has no overall bound: repeated fields, empty parts and part headers are never charged

- **Severity / CWE:** Low / CWE-770, CWE-400
- **Status:** Confirmed for the code path; not verified whether an outer deadline ends such a request
- **Module:** Language formats
- **Location:** `internal/formats/pypi/upload.go:151-179` (`readForm`), `:182-230` (`readPart`), the constants at `:30-34`
- **Description:** `maxFormBytes` (16 MiB) is charged only for the bodies of unknown fields (`:222-228`). Three things
  are never charged: a repeated known field (`:action`, `name`, `version`, `sha256_digest`, …) is read up to 64 KiB each
  time and dropped if already seen (`:209-220`); a part with an empty body costs nothing; after the first part
  `pre.left = -1` (`:173`) lifts the preamble limit, so later part headers are bounded only by the default of Go's
  `mime/multipart` (10 MiB per part, held in memory). There is no part count, and the body is not wrapped in
  `Ingest().Bound` (Cargo's publish is). No `MaxBytesReader` was found in `internal/api/dispatch` or
  `internal/httpserver`; `http.Server.ReadTimeout` is 0 (`internal/httpserver/server.go:58`).
- **Trigger condition:** A caller who passes the coarse check (`deploy` on a local PyPI repository; any deploy token)
  sends one `multipart/form-data` POST with an endless run of repeated or empty parts.
- **Impact:** One request streams without limit past the repository's upload limit (R-STOR-117), holding a handler
  goroutine, CPU and up to about 10 MiB of transient memory per part header. Nothing is stored, no data is exposed.
- **Fix recommendation:** Bound the whole body and count the parts.
  ```go
  body, err := rq.Host.Ingest().Bound(ctx, rq, rq.Body, rq.ContentLength)
  // multipart.NewReader(body, boundary); parts++ > maxParts (e.g. 1024) -> 400
  // charge every non-content part (known fields too) to rest; keep `pre` active for part headers
  ```
- **Regression test:** `internal/formats/pypi`: an upload with 100,000 repeated `name` parts, and one with a single 1 MiB
  part header, each answer 413/400 after a bounded number of bytes read (counted on the test's body reader).
- **Dependencies:** the documented gap H-322 (no whole-request read deadline) makes it worse. SEC-035 touches the same
  function.

### SEC-034: npm remote: upstream version keys are not validated as SemVer and go unescaped into the rewritten tarball URL

- **Severity / CWE:** Low (close to Info) / CWE-116, CWE-20
- **Status:** Confirmed
- **Module:** Language formats
- **Location:** `internal/formats/npm/remote/check.go:182-227` (`readVersions`);
  `internal/formats/npm/remote/rewrite.go:61,64` (`Entry`, `attestationsAt`); `internal/formats/npm/remote/document.go`
  (`OrderVersions` keeps "a text that is no version")
- **Description:** `readVersions` requires only that the key equals the entry's `version` and that the name matches; the
  key may be any string. `Entry` builds `dist.tarball = prefix + basename + "-" + version + ".tgz"` by concatenation, so
  `/`, `..`, `?` and `#` in an upstream key shape the path, query or fragment of a URL Quader serves under its own base.
  The host is never upstream-controlled.
- **Trigger condition:** The operator of, or a man in the middle at, a remote repository's upstream serves a package
  document with a non-SemVer version key; any reader of the remote or of a virtual repository above it receives it.
- **Impact:** A served document carries a `dist.tarball` pointing at another path on the same Quader host. npm, pnpm and
  Yarn select only SemVer keys, so the practical impact is confined to tools that read `dist.tarball` without validating
  the key.
- **Fix recommendation:** In `readVersions`, refuse or drop a key that `semver.Parse` rejects (the mirror plan already
  does, `docs/spec/formats/npm.md:5250`), and `url.PathEscape(version)` in `Entry` and `attestationsAt`.
- **Regression test:** `internal/formats/npm/remote`: a document with a key containing `/../` and `?`: `Check` refuses
  it, or the `dist.tarball` of `Rewrite`'s output parses to a path whose last segment is exactly
  `<basename>-<escaped>.tgz`.
- **Dependencies:** none.

### SEC-035: A PyPI upload spools the file before the project permission and ownership are decided

- **Severity / CWE:** Info / CWE-400
- **Status:** Confirmed (no H-id found; the reviewer searched `docs/spec/formats/pypi.md` for a few phrases only, an
  entry may exist under other wording)
- **Module:** Language formats
- **Location:** `internal/formats/pypi/upload.go:93-102` (`handleUpload`: `readForm` spools `content` at `:190`,
  `publish` at `:328` authorizes afterwards)
- **Description:** The same shape as the documented H-334 for NuGet: the project name is a form field and may follow
  `content`, so only the coarse `deploy` check precedes the spool.
- **Trigger condition:** A caller with `deploy` on the repository but not on the named project.
- **Impact:** Spool and metadata-read cost per refused upload, bounded by the upload limit.
- **Fix recommendation:** When `name` arrives before `content` (Twine's order), run `Authorize` and `CheckOwnership`
  before spooling; otherwise as today.
- **Regression test:** `internal/formats/pypi`: a form with `name` first for a project the caller may not write is
  refused with zero bytes spooled.
- **Dependencies:** SEC-033 (the same function).

### SEC-036: The apk v3 (ADB) index decode allocates quadratically, before the signature is checked

- **Severity / CWE:** High / CWE-789, CWE-405
- **Status:** Confirmed (static trace; sizes computed from the code's bounds, nothing was run)
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/apk/adb/decode.go:98-133` (`ReadIndex`), `:169-180` (`(*doc).info`: `i.Hash =
  []byte(hashes)`, `hex.EncodeToString([]byte(commit))`); `internal/formats/apk/adb/adb.go:108` (`newDoc`), `:127-147`
  (`slots`, the only place that spends budget), `:158-188` (`blob`, no spend); `internal/formats/apk/remote.go:175-204`
  (`PrepareFill`, `indexReadCost`, `verifyIndex`: `readIndexFile` at 200 runs before `f.verify(keys)` at 204); the other
  callers of `readIndexFile`: `internal/formats/apk/handlers_remote.go:35`, `virtual.go:591`, `exposed.go:137`;
  `internal/formats/apk/apkfile/info.go` (`Info.Check` validates only name, version and arch)
- **Description:** The decode budget is `len(payload)+4096` and is charged only per array or object slot. A blob costs
  nothing and may cover any range of the payload. `info()` copies the `hashes` blob into a new `[]byte` and hex-encodes
  `repo-commit` (twice the size), and every decoded `Info` is kept in `ix.Packages`. The packages array may reference
  the same package-info object N times, with N up to about L/8 for a payload of L bytes. Retained memory is therefore
  about N × L, roughly L²/8: about 8 GiB for a 256 KiB payload, far more near the 64 MiB limit. `workmem.Charge` accounts
  at most `min(size*12, 512 MiB)`, and a compressed ADB block makes the fetched document smaller still.
- **Trigger condition:** Whoever controls the bytes of the `Packages.adb` an apk remote fetches: the upstream's
  operator, a man in the middle on an `http://` upstream, or a user who may create a remote or point it at a host they
  control within the egress policy. No trusted signature is needed, because parsing precedes verification. The
  administrator's connection test and the virtual and exposed index readers reach the same code. Uploaded packages
  (`ReadPackage`) decode one info and are not affected.
- **Impact:** The replica that handles the fill is killed for memory, repeatable on every index refresh.
- **Fix recommendation:** Bound the copied fields and charge the copies; verify the signature block before decoding
  values (it covers only the block digest `readFile` already computed).
  ```go
  if len(hashes) > sha512.Size || len(commit) > 64 { return i, fmt.Errorf("a package's hashes or commit is too long") }
  if err := d.spend(len(hashes) + 2*len(commit)); err != nil { return i, err }
  ```
- **Regression test:** `internal/formats/apk/adb`: an index whose packages array names one info object many times with a
  hashes blob spanning the payload: `ReadIndex` returns `apkfile.InvalidIndex` and allocates O(payload)
  (`testing.AllocsPerRun` or a `runtime.MemStats` delta).
- **Dependencies:** none. H-4035 covers only the connection test reading outside the memory guard. Who may point a
  remote at a host is module 9's question.

### SEC-037: An RPM upload skips the fine-grained deploy decision when the header's ARCH ends in a dot

- **Severity / CWE:** Medium / CWE-863
- **Status:** Confirmed (static trace)
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/rpm/upload.go:146-214` (`publish`: `named := info.Package != ""`, `Authorize` only `if
  named`; the later comment "deploy on it was decided above"), `:261-269` (`checkVersion`);
  `internal/formats/rpm/paths.go:226-255` (`fileName`, `fileForm`); `internal/formats/rpm/routes.go:171-187`
  (`Classify`); `internal/formathost/state.go:180-190` (`recheck` returns nil when no decision was recorded);
  `internal/formathost/host.go:338-373` (`Authorize`); `internal/authz/pattern.go:218-220` (a repository-level
  coordinate matches any grant); `internal/api/dispatch/dispatcher.go:459` (the coarse check)
- **Description:** `publish` authorizes deploy on package, version and path only if `fileForm` can split the file name.
  `checkVersion` admits an ARCH with a trailing dot (it refuses only empty, `-`, `/` and a leading dot). For such a
  header `fileName()` gives `<n>-<v>-<r>.<arch>..rpm`, a valid path segment and a `kindPackage` path, but `fileForm`
  returns `ok=false` because the arch after the last dot is empty. The upload then passes `want == rp.file` and is
  committed with no `Host.Authorize` call. Only the dispatcher's coarse check ran, and that passes for any deploy grant
  in the repository whatever its package or path patterns. A smaller mismatch on the same path: the authorized version
  is the file name's `<v>-<r>` (no epoch, and shifted when the arch contains a dot), while the stored version is the
  header's EVR.
- **Trigger condition:** An authenticated subject with any deploy right in a local RPM repository that is narrowed by
  pattern: a policy grant with package or path include or exclude, a token scope, or a CI mapping; also anyone with
  deploy when the repository itself has include or exclude patterns.
- **Impact:** Grant, token-scope and repository include and exclude patterns (R-REPO-005) are bypassed for the stored
  package name and path, and no `authz.write.allowed` record is written for the write (R-AUTHZ-029). `CheckOwnership`
  and the shadow check still run, so a name owned by someone else stays protected where ownership applies; a first
  version of an unclaimed name can be planted (name squatting, shadowing in virtual repositories). dnf does not install
  an unknown arch, so this is an integrity and policy bypass, not direct code delivery.
- **Fix recommendation:** Decide on the header's identity unconditionally after `read`, and validate ARCH.
  ```go
  target := formats.Target{Package: in.name, Version: in.evr, Path: p, Actions: []formats.Action{formats.ActionDeploy}}
  if err := rq.Host.Authorize(ctx, rq, target); err != nil { return nil, false, err }
  ```
  In `checkVersion`, refuse an ARCH outside `[A-Za-z0-9_]+`; refuse when `fileForm(want)` does not return the header's
  own fields.
- **Regression test:** `internal/formats/rpm`: (1) a property test: for every (version, release, arch) `checkVersion`
  admits, `fileForm(fileName(…))` is ok and returns the same fields; (2) a publish with a subject whose grant includes
  only another package pattern and a header ARCH `noarch.` ends in 403 or 422 and no item.
- **Dependencies:** none. A general guard is worth its own change: `formathost.recheck` returning nil when no decision
  was recorded lets any format commit a write without a fine-grained decision; a commit without a recorded decision
  should fail closed.

### SEC-038: Terraform Git source: the archive written from a fetched tree has no bound on expanded bytes and no deadline

- **Severity / CWE:** Medium / CWE-409, CWE-400
- **Status:** Confirmed (static trace; not verified: whether the engine closes the pipe of `acceptGitPack` when the
  client aborts)
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/terraform/git_pack.go:46` (`defaultGitBounds`), `:386-404` (`treeArchive`), `:407-467`
  (`writeTree`), `:481-512` (`acceptGitPack`: `gitArchive(context.Background(), …)`)
- **Description:** The pack is bounded (64 MiB inflated, 200,000 objects, 10,000 tree entries), but `writeTree` writes
  each entry's blob in full and counts only entries. One blob near the byte budget may be named by every entry, so a
  pack of a few hundred KiB can expand to about 10,000 × 64 MiB of tar through gzip. A highly compressible blob keeps
  the gzip output under `proxy.max_artifact_bytes` (10 GiB by default), so that cap does not stop it. The goroutine runs
  on `context.Background()`; only a closed pipe ends it.
- **Trigger condition:** An upstream module registry of a Terraform remote (or a module author on it) names a
  `git::https://…` source on a host the remote's egress admits, with a crafted pack. The GitHub short form goes to
  codeload and does not reach this path.
- **Impact:** Tens of CPU-minutes and hundreds of MiB of spool per request before the fill's inspection refuses the
  archive; repeatable per module version or ref.
- **Fix recommendation:** Count written bytes in `writeTree` against a bound (the format's `StreamBytes` /
  `UncompressedBytes`) and return `gitTooLarge`; pass the fetch's context with a deadline instead of
  `context.Background()`.
- **Regression test:** `internal/formats/terraform`: `treeArchive` over a synthetic object map whose tree names one blob
  N times fails with `gitTooLarge` once the byte bound is crossed, and stops when its context is cancelled.
- **Dependencies:** none. `docs/security/terraform.md` states the pack bounds only. Same class as SEC-028, SEC-029,
  SEC-031 and SEC-036 (cost not bounded by the size of the input).

### SEC-039: conda: raw members of an uploaded `info/index.json` are copied byte for byte into the shared `repodata.json`

- **Severity / CWE:** Medium / CWE-20, CWE-436
- **Status:** Confirmed for the server path; the clients' behaviour is reasoned, not run
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/conda/condapkg/record.go:61-82` (`ParseIndex`, `ix.Members[k] = compact(v)`), `:211-243`
  (`Members`, `ClassicJSON`), `:295-312` (`writeObject` writes `m.JSON` verbatim), `:324-330` (`compact`);
  `internal/formats/untrusted/json.go:17,66-78` (`CheckJSON`/`UnmarshalJSON`: depth and member count only);
  `internal/formats/conda/repodata/repodata.go:48` (`Writer.Add`); `internal/formats/conda/index.go:215`;
  `internal/meta/postgres/migrations/00298_conda.sql` (`record bytea`)
- **Description:** Every member of `index.json` except the validated and Quader-written ones is kept as
  `json.RawMessage` and written unchanged into every later `repodata.json` of the subdir. Go's decoder accepts invalid
  UTF-8 inside strings, unpaired `\ud800` escapes and duplicate keys in nested objects, and `RawMessage` preserves the
  raw bytes. The shard path re-encodes through `MsgpackWriter.JSON` and is not affected; the classic file is.
- **Trigger condition:** One user with deploy on a local conda repository uploads a package whose free-form member (for
  example `license_family`, or any unknown key) holds such bytes.
- **Impact:** `repodata.json` (and `.zst`, and a virtual repository merging it) becomes a document strict parsers refuse
  (clients built on serde_json or simdjson, Python's UTF-8 decode): the whole subdir is broken for every consumer until
  the package is deleted. One uploader denies service to all readers of the repository.
- **Fix recommendation:** Re-encode each kept member canonically in `ParseIndex`: reject `!utf8.Valid(data)`, decode
  with `UseNumber`, re-marshal with `SetEscapeHTML(false)`, refuse unpaired surrogates and duplicate keys. Or build the
  classic record from the same decoded tree the shard uses.
- **Regression test:** `internal/formats/conda/condapkg`: `ParseIndex` with a member holding byte 0xFF or `"\ud800"`
  returns `conda_invalid_package`. `internal/formats/conda/repodata`: `utf8.Valid` and a strict round trip of the
  writer's output.
- **Dependencies:** SEC-041 and SEC-042 are the same class (Quader and a client reading one document differently); a
  strict decoder in `internal/formats/untrusted` (exact keys, no duplicates, valid UTF-8) serves all three.

### SEC-040: Algorithms against the "no RSA, post-quantum where possible" policy that the ecosystem does not force

- **Severity / CWE:** Low (policy) / CWE-327
- **Status:** Confirmed
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/apk/adb/sign.go:107` (v3 index signing with the repository's RSA key; the verifier at
  `:68-70` already accepts ECDSA P-256); `internal/repokeys/rsa.go:32,63` (RSA 4096 generation);
  `internal/formats/rpm/remote.go:236-237,261` and `internal/formatdata/rpm/remote_parse.go:318` (SHA-1 accepted as the
  binding checksum of an upstream's repodata and packages); `internal/formats/rpm/repodata/upstream.go:45-46`
  (`validChecksum`); `internal/formats/apk/apkfile/signature.go:64` (`.SIGN.RSA.`: RSA with SHA-1 accepted for v2)
- **Description:** Three choices are not dictated by a client: apk v3 repositories are signed with RSA although the v3
  format and Quader's own verifier support ECDSA P-256; an rpm upstream that lists only `sha`/`sha1` checksums is
  accepted, so SHA-1 is the only binding between a verified repomd and the primary and package bytes; apk v2 signatures
  over SHA-1 are accepted with no setting to refuse them. No post-quantum algorithm is used anywhere in the module's
  scope.
- **Trigger condition:** Depends on configuration and ecosystem; no attacker step today beyond a SHA-1 collision
  capability for the rpm case.
- **Impact:** A deviation from the policy; weaker long-term integrity for v3 indexes and SHA-1-only upstreams.
- **Fix recommendation:** Offer and default to an ECDSA P-256 repository key for v3 indexes. Per-remote settings that
  refuse SHA-1 checksums (rpm) and SHA-1 signatures (apk v2), refusing by default where the upstream offers SHA-256.
- **Regression test:** `internal/formats/apk/adb`: sign and verify with a P-256 key. `internal/formats/rpm`: a remote
  with the setting refuses a repomd whose data carry only `sha1`.
- **Dependencies:** SEC-026 and module 11 (the consolidated RSA decision). Partly documented: H-4025 and H-4027
  (`docs/spec/formats/alpine.md`), H-3734 (`docs/security/terraform.md`), H-1163 (`clamav-definitions.md`); the v3 RSA
  choice (Q-APK-4) and the SHA-1 rpm checksums have no H-id.

### SEC-041: Ansible `MANIFEST.json` and `FILES.json` are read with Go's case-insensitive, duplicate-merging decoding

- **Severity / CWE:** Low / CWE-436
- **Status:** Suspicion (the effect on the client is not verified: ansible-galaxy appears to take install path and
  dependencies from the server)
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/ansible/collection/archive.go:345-357` (`manifestDoc`, `readManifest`), `:460-474`
  (`filesDoc`, `checkFiles`); `internal/formats/untrusted/json.go:66-78`
- **Description:** `encoding/json` matches `collection_info`, `Collection_Info`, `files`, `FILES` and so on to the same
  field. A second `collection_info` object merges into the map; a second `files` list replaces the first. ansible-galaxy
  (Python) reads only the exact key. One tarball can therefore show Quader one namespace, name, version, dependency set
  or file list and show the client another.
- **Trigger condition:** A user with deploy on a local Ansible repository uploads a collection with case-variant
  top-level keys.
- **Impact:** Quader authorizes, indexes, documents and serves dependency metadata from one reading while the installed
  MANIFEST shows another.
- **Fix recommendation:** Decode the top level into `map[string]json.RawMessage`, require the exact keys, refuse
  duplicates and case-variant keys.
- **Regression test:** `internal/formats/ansible/collection`: an archive whose `MANIFEST.json` has both
  `collection_info` and `Collection_Info` is refused with `ReasonManifestInvalid`; the same for `files`/`FILES`.
- **Dependencies:** SEC-039 (shared strict decoder).

### SEC-042: rpm upstream primary: repeated child elements inside one `<package>` are not refused

- **Severity / CWE:** Low / CWE-436
- **Status:** Suspicion (the client parser's behaviour is not verified; from the reviewer's memory libsolv takes the
  last occurrence like Quader, other consumers were not examined)
- **Module:** OS and infrastructure formats
- **Location:** `internal/formats/rpm/repodata/upstream.go:192-269` (`primaryRow.token`, `span`, `done`), `:146`
  (`Relocate`)
- **Description:** For an upstream `<package>` the reader keeps the last `<name>`, `<location>` and `<checksum>`.
  `Relocate` rewrites only the last `<location>`, and the raw element is copied into the merged primary of a virtual
  repository that Quader signs. A client that reads the first occurrence would see another name or href than the one
  Quader's filtering, shadow rules and relocation decided on.
- **Trigger condition:** A hostile upstream of an rpm remote that is a member of a virtual repository.
- **Impact:** Only if a client parser takes the first occurrence.
- **Fix recommendation:** In `primaryRow.token`, refuse a second `<name>`, `<arch>`, `<version>`, `<checksum>` or
  `<location>` at depth 1 of a package.
- **Regression test:** `internal/formats/rpm/repodata`: `ReadPrimary` over a package with two `<location>` elements
  returns the malformed-metadata error.
- **Dependencies:** SEC-039 (same class).

### SEC-043: Private ranges are reachable by default, so a project Owner can aim remotes and upstream tests at internal services

- **Severity / CWE:** High / CWE-918
- **Status:** Confirmed. **Documented** as H-6, H-282, H-393 and H-516 (`docs/security/egress.md`,
  `docs/spec/authorization.md`); it has a section here all the same because of its severity and because it is the
  trigger of SEC-036 and SEC-038 for a non-administrator
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/config/outbound.go:105` (the default `deny_cidrs`); `internal/outbound/policy.go:64,153,168`
  (`check`, `checker`, `control`); `internal/repository/delegated.go:133` (`checkDelegatedRemote`);
  `internal/outbound/conntest.go:327` (`exchangeOf`); `internal/api/v1/upstream_api.go:87` (`TestUpstream`)
- **Description:** The default deny list covers loopback, link-local, the cloud metadata addresses, multicast and
  `::/96`. It does not cover 10/8, 172.16/12, 192.168/16, 100.64/10, fc00::/7 or 198.18/15. Only a generic remote with
  `privateAddresses` off adds the private-range check (`checkPrivate`). A redirect or an upstream document may also name
  any address that is not denied, because redirects have no host allow-list (credentials are dropped, the dial is still
  made).
- **Trigger condition:** A holder of `repositories:write-config`, or a project Owner, creates a remote or runs the
  unsaved upstream test with a URL on a cluster or private address; or a hostile upstream redirects there.
- **Impact:** Internal HTTP services are read through the cache, or through the first 1 KiB of a failed stage's answer,
  with status and headers. The staged test is a port and service oracle, limited to 60 tests per hour per principal.
- **Fix recommendation:** Deny private and cluster ranges by default for the purpose `remote`, with operators opening
  `allow_cidrs`. At the least apply `WithoutPrivateAddresses` to every remote a restricted writer saves or tests, for
  all formats. Ship an egress NetworkPolicy with the chart.
- **Regression test:** `internal/outbound`: a factory with the default configuration and a `PurposeRemote` client
  dialing 10.0.0.1 through the test resolver gets `ErrEgressDenied`. `internal/repository`: an Owner's remote of any
  format resolves `PrivateAddressesDenied() == true`.
- **Dependencies:** SEC-045 and SEC-046 build on it; it widens SEC-036 and SEC-038 from "a hostile upstream" to "any
  project Owner". By the stage rule (pre-alpha, no backward compatibility) the default can simply change.

### SEC-044: Kept `remote.sources` keys survive a change of `remote.url`

- **Severity / CWE:** Medium / CWE-441, CWE-522
- **Status:** Confirmed (the write rule traced; the use path read in `upstream/source.go` and Terraform's
  module-location handling)
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/repository/delegated.go:57-61,83-93,96-102,140` (`remoteWriteRules`, `credentialMoves.of`,
  `checkKeptCredential`, `checkDelegatedRemote`); used in `internal/proxy/upstream/source.go:144,187,236,261`
  (`AllowedSource`, `SourceContext`, `s3Host`, `gcsToken`)
- **Description:** Q-REPO-503 forces the password and the sensitive headers to be entered again when the URL changes
  (`credentialHostsWiden`). The source keys follow other rules: the SSH key moves only when `knownHosts` gains a host,
  the S3 secret only when a `sendCredentials` extra host is added, and the GCS key never. A write that changes only
  `remote.url` may therefore keep all three with `{"set": true}`. The upstream registry's download answer decides which
  repository or object those keys fetch.
- **Trigger condition:** An administrator stored a source key on a Terraform remote. A project Owner, or any writer who
  cannot read the sealed key, updates the remote with a new `url` on a registry they control and `{"set": true}` for the
  key. That registry's answer names any repository on the pinned SSH hosts, any object on AWS S3 hosts, or any object in
  Google storage that the key reads.
- **Impact:** The writer reads everything the stored key can read on those hosts, served back as a module version to
  every reader of the remote: the confused-deputy case the password rule exists to prevent.
- **Fix recommendation:** Treat a changed `url` as a move for `FieldSourcesSSHKey`, `FieldSourcesS3Secret` and
  `FieldSourcesGCSKey` (`ssh`, `s3` and a new `gcs` flag each include `next.URL != stored.URL`); update
  `credentialMovesDetail` and Q-REPO-503.
- **Regression test:** `internal/repository` (delegated write tests): an update of a Terraform remote with a changed
  `url` and `{"set": true}` for `sources.ssh.key`, `sources.s3.secretAccessKey` and `sources.gcs.key`, for a restricted
  and an unrestricted caller, each ends in `422 secret_value_required`.
- **Dependencies:** SEC-049 is the same rule missed for the outbound proxy's password. H-3738
  (`docs/security/terraform.md`) covers a hostile or taken-over upstream, not a writer replacing the upstream.

### SEC-045: A failed connection-test stage shows a redirect's `Location` with its query values

- **Severity / CWE:** Low / CWE-200, CWE-532
- **Status:** Confirmed
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/probe.go:200-211,241-273` (`answered`, `sensitiveHeader`, `headFacts`);
  `internal/outbound/conntest.go:327-344` (`exchangeOf`)
- **Description:** The exchange's request URL is scrubbed (`scrub.RequestURL`; `Scrubber.HandedURL` exists precisely
  because "a signed address carries its credential there"). The answer's headers are redacted only by header name and
  by the test's named secrets: `Location`, `Content-Location`, `Link` and `Refresh` are returned verbatim.
- **Trigger condition:** An upstream test whose last exchange is a 3xx that `CheckRedirect` refuses
  (`too_many_redirects`, for example with `proxy.max_redirects: 0`; https to http; a same-host mark), where the redirect
  target is a pre-signed URL issued to the repository's stored account.
- **Impact:** The caller, who may be a project Owner testing a saved remote whose credential an administrator stored
  and the Owner cannot read, receives a time-limited signed URL obtained with that credential. It also lands wherever
  the test result is logged or streamed.
- **Fix recommendation:** In `headFacts`, render URL-valued headers through `Scrubber.HandedURL`.
- **Regression test:** `internal/outbound` (connection-test tests): an httptest upstream answers 302 with `Location:
  https://other.example/x?sig=abc` and the client has `WithMaxRedirects(0)`; the failed stage's exchange header holds no
  `abc`.
- **Dependencies:** SEC-043. H-3925 (the exchange hides a secret only in known forms) is related; this form is not
  named.

### SEC-046: The automatic claim is silently skipped at 1000 claims

- **Severity / CWE:** Low / CWE-693, CWE-427
- **Status:** Confirmed (specified as Q-REPO-106 in `docs/spec/repositories-and-proxy.md`; no H-id found)
- **Module:** Outbound requests, proxy, mirror, virtual (the dependency-confusion guard)
- **Location:** `internal/repository/routing.go:1059-1061` (`decideAutoClaim`); `internal/repository/claims.go:36`
  (`MaxClaims`)
- **Description:** The first publish of a name into a local repository normally writes an exact claim that keeps the
  remote members of a virtual repository from serving that name. At `MaxClaims` the result is `AutoClaimLimit` and the
  publish goes on without a claim.
- **Trigger condition:** A local repository with at least 1000 claims that is a member of a virtual repository with a
  remote member; a new private name is published.
- **Impact:** The name is protected only by the resolution order. Where a format merges versions, a higher upstream
  version of the same name can be served: dependency confusion for exactly the installations with the most private
  packages.
- **Fix recommendation:** Refuse the publish at the limit unless a wildcard claim covers the name, or exempt automatic
  exact claims from the limit, or show the state as a warning on the repository.
- **Regression test:** `internal/repository`: a repository with `MaxClaims` patterns publishes a new name; a refusal or a
  claim follows, never a silent `AutoClaimLimit`.
- **Dependencies:** none.

### SEC-047: The outbound proxy's stored password is kept when scheme or port change

- **Severity / CWE:** Info / CWE-522
- **Status:** Confirmed for the code; the impact needs an administrator's own edit
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outboundproxies/proxies.go:206` (the password check in the update path)
- **Description:** The proxy password must be entered again only when the host name changes
  (`strings.EqualFold(old.Hostname(), u.Hostname())`). A change from `https://` to `http://`, or to another port on the
  same host, keeps it.
- **Trigger condition:** A holder of `settings:write` edits a proxy from https to http, or to another port, keeping the
  password.
- **Impact:** The Basic proxy credential goes in clear, or to another service on that host.
- **Fix recommendation:** Compare scheme, host and port.
- **Regression test:** `internal/outboundproxies`: an update with a changed scheme and a kept password ends in the
  value-required refusal.
- **Dependencies:** SEC-044 (the same rule). Q-REPO-572 names the host rule only.

### SEC-048: A named client certificate may be presented to an `https://` outbound proxy

- **Severity / CWE:** Info / CWE-295
- **Status:** Suspicion (Go's `net/http` handshake to an https proxy with the transport's `TLSClientConfig` was not read
  again)
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/factory.go:468-484`; `internal/outbound/certificates.go:57-70,88-101`
  (`namedCertGetter`, `certChoice.presents`)
- **Description:** `presents` decides by the target host. The certificate pool's `GetClientCertificate` answers any
  handshake of that pool, which would include the TLS handshake to an https proxy that asks for a certificate.
- **Trigger condition:** A remote with `clientCertificate`, an `https://` outbound proxy that asks for a client
  certificate, and a request to a host the certificate names.
- **Impact:** The proxy learns the certificate and receives a handshake signature. It gets no key and nothing it can
  replay.
- **Fix recommendation:** In the getter, compare `info.Context()` or the peer name with the target; or give the proxy
  handshake a TLS configuration of its own.
- **Regression test:** `internal/outbound`: a TLS proxy stub with `ClientAuth: RequestClientCert` sees no peer
  certificate.
- **Dependencies:** none (Q-REPO-594).

### SEC-049: A client that refuses private addresses dials a known proxy address without that refusal, also as a target

- **Severity / CWE:** Info / CWE-918
- **Status:** Suspicion (not traced whether a bypass entry can match the proxy's own host)
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/factory.go:426-444` (`seen.has(addr)`); `internal/outbound/proxies.go:228-239` (`use`)
- **Description:** Once a proxy's `host:port` is in `seen`, any dial of that string uses the dialer without the private
  check. That includes a direct dial where the request's target is that same `host:port` and the proxy's bypass list
  matches it.
- **Trigger condition:** A generic remote with private addresses off whose URL or redirect names the proxy's own
  address, and a bypass rule covering it.
- **Impact:** Origin-form requests reach the proxy port on a private address.
- **Fix recommendation:** Mark proxy dials through the request context instead of by address string.
- **Regression test:** `internal/outbound`: a direct request to the proxy's address after a proxied one gets
  `ErrEgressDenied`.
- **Dependencies:** SEC-043.

### SEC-050: Copying an item skips the gates and delivery rules a download of the source must pass

- **Severity / CWE:** Medium / CWE-863
- **Status:** Confirmed for the missing check (not verified: for which formats a version that was only examined is already
  described well enough to be copied; npm has a `not_described_yet` refusal)
- **Module:** Stored content and file serving
- **Location:** `internal/files/copy.go:515` (`decideUnits`), `:579` (`refuseUnit`), `:284` (`runCopy`);
  `internal/items/copy.go:795` (`lockSources`), `:828` (`linkCopy`); entry `internal/api/v1/copy_api.go:25-84`, which adds
  no check of its own
- **Description:** Source paths are decided only with `PathsAllowed(..., read)`, or `delete` for a move. Target paths are
  decided with `deploy`, the patterns, the quota and `overwrite`. Nothing asks whether the source file would be served to
  this caller now: the copy skips the repository's include and exclude patterns, the format's `ServeCheck`, the malware,
  vulnerability and signature gates, the remote delivery rules, and the state "withheld by examination". Deploy by
  checksum asks all of this through `servable` (`internal/files/deploy_checksum.go:164`), and
  `internal/formathost/ingest.go` (`linkSource`) states the principle: "so a link can never check less than a read".
- **Trigger condition:** A caller with `read` on the source and `deploy` on any local repository that can take the copy,
  for example in a project of their own without policies. The strongest case is a remote in delivery mode `onlyAllowed`:
  a reader asks for an unapproved version, the default examination on request stores it undelivered, and the reader
  copies it by path or by package and version into the other repository.
- **Impact:** The caller downloads content the source repository withholds, without the approval. For content held by a
  malware, vulnerability or signature gate, only the target's policy counts. The copy's answer also confirms that an
  examined, withheld version exists, which Q-CUR-283 means to hide.
- **Fix recommendation:** Ask per source file before a unit is allowed, and again in every job batch.
  ```go
  ok, err := s.servable(ctx, c, op.source, f.Source)
  if err != nil { return nil, nil, nil, err }
  if !ok { /* refuse the unit with the gate's code; a withheld path answers as missing */ }
  ```
  Use a batched form for large plans. If the owner keeps "the target's gates decide" for scans, apply this at least to
  delivery rules and examinations.
- **Regression test:** `internal/files`: a remote whose rules do not deliver a stored version, and a caller with `read`
  there and `deploy` on a local repository: the copy by path and by version is refused and nothing appears in the
  target. The same with a malware hold. One integration case in the npm area.
- **Dependencies:** none. Q-STOR-765 (`docs/spec/storage.md`) and Q-MAL-158 (`docs/spec/malware-scanning.md`) let the
  target's gates decide a copy; neither mentions delivery rules, examinations or the source's gates.

### SEC-051: A cleanup preview's `bytesFreed` says exactly whether other repositories hold the same content

- **Severity / CWE:** Low / CWE-203, CWE-200
- **Status:** Confirmed
- **Module:** Stored content and file serving
- **Location:** `internal/meta/postgres/queries/cleanup.sql:284-300` (`CleanupVersionsFreed`, `CleanupItemsFreed`),
  `:527-549` (`CleanupCachedItems`, column `shared`); `internal/cleanup/run.go` (`freed`, `preview`, `removeUnits`);
  `internal/cleanup/draft.go:47`; `internal/api/v1/cleanup_api.go:208,877,1187`
- **Description:** The queries look for another holder of the blob in `items` over all repositories, trash included, with
  no filter for what the caller may read. The result is returned per item and in total by the preview of an unsaved
  rule, by the run's items and by the CSV report.
- **Trigger condition:** A caller with `manage` and `delete` on one repository, for example a project Owner, stores a
  file there and previews a rule that selects it (a rule needs at least one condition, such as a minimum age).
- **Impact:** `bytesFreed` is 0 instead of the file's size when any other item in the installation holds the same bytes,
  private and hidden repositories included: an exact, repeatable existence test for known content. The documented
  deduplication signal is a timing signal only. No content is disclosed.
- **Fix recommendation:** For callers who are not instance administrators, count only holders in repositories they may
  read (or only in the same project), or label the value an estimate. Keep the exact figure for administrators.
- **Regression test:** `internal/cleanup` (integration): one blob in two projects; the Owner of the first previews a rule
  on their file with and without the second copy, and both answers are identical.
- **Dependencies:** none. The figure is specified (R-STOR-042); H-13 and H-552 (`docs/spec/storage.md`) accept only the
  timing signal of an upload.

### SEC-052: A repository's property sets name every other repository the set is assigned to

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed for an authenticated reader (not verified: an anonymous reader of a public repository; the action
  branch of `decide` in `internal/api/v1/authorize.go` has no separate refusal for anonymous callers, the final decision
  was not traced)
- **Module:** Stored content and file serving
- **Location:** `internal/api/v1/properties_api.go:333` (`ListRepositoryPropertySets`), `:352`
  (`SetRepositoryPropertySets`), `:146` (`propertySetRep`); `internal/meta/postgres/queries/properties.sql:42-58`
  (`ListPropertySets`)
- **Description:** The repository-scoped answers use the same representation as the administrator's list. Its
  `repositories` field holds `<projectKey>/<repoKey>` of every assigned repository, unfiltered.
- **Trigger condition:** `read` on one local or remote repository with an assigned set (`manage` for the `PUT`), where an
  administrator assigned the same set to repositories of other projects.
- **Impact:** Names of projects and of private or hidden repositories are disclosed, although R-AUTHZ-016 answers 404
  for them.
- **Fix recommendation:** Leave `repositories` empty in both repository-scoped answers, or filter it to repositories the
  caller may read.
- **Regression test:** `internal/api/v1`: one set assigned to a readable repository and to a private one in another
  project; the reader's answer does not contain the private name.
- **Dependencies:** none. Same class as SEC-023. H-2830 (`docs/spec/storage.md`) gives exactly this content as the reason
  why the instance-wide list needs `repositories:read-config`, but does not say that the repository-scoped answer returns
  it too.

### SEC-053: Copy and move results name source files the caller may not read

- **Severity / CWE:** Low / CWE-200, CWE-862
- **Status:** Confirmed
- **Module:** Stored content and file serving
- **Location:** `internal/files/copy.go:579-600` (`refuseUnit`), `:130-154` (`Copy`, which prepends the plan's messages
  and versions); `internal/items/copy.go:252` (`planFiles`), `:272` (`generatedSkipped`), `:280` (`planVersions`)
- **Description:** A refused source item is reported with its full path, and every other file of its unit is listed as
  "Not copied". The plan's own messages are written before any per-path decision and returned unfiltered. Listing,
  search and delete leave such names out.
- **Trigger condition:** A caller whose `read` grant excludes paths or packages below a folder they may read sends a copy
  of that folder. `dryRun` is enough, and `deploy` on the target is not needed as long as the target is visible.
- **Impact:** Names of excluded files, packages and versions; no content.
- **Fix recommendation:** Decide `read` on all planned source paths first, also for a move. Drop unreadable ones from
  messages and versions, or report only a count without paths.
- **Regression test:** `internal/files`: a grant with an exclude below a readable folder; a dry run of the folder does
  not contain the excluded name in `messages` or `versions`.
- **Dependencies:** SEC-050 touches the same decision (`decideUnits`, `refuseUnit`). Same class as SEC-023.

### SEC-054: The deduplication keys of copy, move, restore and delete jobs leave out options and the caller

- **Severity / CWE:** Low / CWE-1023
- **Status:** Confirmed
- **Module:** Stored content and file serving
- **Location:** `internal/files/copy.go:655` (`enqueueCopy`); `internal/files/trash.go:574` (`enqueueRestore`), `:581-600`
  (`selectionKey`); `internal/items/delete.go:574`; `internal/jobs/queue.go` (`insertJob`); `internal/jobs/kinds.go:20`
- **Description:** The copy key holds the kind, the source, the target and the target path. It omits `dryRun`,
  `overwrite`, `stopOnError`, `copyProperties`, the target package and version, and the caller. The restore key omits
  options and caller and cuts the id list to 200 characters, so different selections can share a key. The delete key is
  only repository and path. An exclusive job with the same key makes the queue return the existing job.
- **Trigger condition:** A request above `storage.delete.max_sync_items` while a job with the same key is queued or
  running, for example a real move during its own dry run, or a second user's request.
- **Impact:** The second request is answered 202 with the first job and never runs. A caller may believe content was
  moved, restored or overwritten when it was not, and the returned job may belong to another user. No rights are gained.
- **Fix recommendation:** Key by a SHA-256 over the canonical request, all options and the full id list, plus the
  subject. If parallel runs on one path must be excluded, answer 409 when the running job's arguments differ.
- **Regression test:** `internal/files`: queue a large copy with `dryRun: true`, then the same copy without it, and expect
  a second job. For the trash, two id lists that share their first 200 characters.
- **Dependencies:** none. Same class as SEC-021 (a job seen by principal, not by request).

### SEC-055: Ansible and Helm multipart uploads have no overall bound

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the code path; not verified whether an outer deadline ends such a request
- **Module:** Stored content and file serving (the `Ingest().Bound` pointer of module 7)
- **Location:** `internal/formats/ansible/publish.go:117-172` (`readPublish`); `internal/formats/helm/upload.go:155-190`
  (`readUpload`); `internal/formats/helm/upload_prov.go:160-200` (`readProvUpload`), `:202` (`discard`)
- **Description:** Neither reader wraps `rq.Body` in `Ingest().Bound`, and neither counts parts. After the first part,
  `pre.left = -1` lifts the only stream limit. Ansible reads 64 KiB of each unknown part and lets the parser drain the
  rest without a limit; the `sha256` part may repeat without end. Helm charges only the bodies of unknown parts, so empty
  parts and part headers cost nothing. Cargo, RubyGems, pub and the Hugging Face commit use `Bound`.
- **Trigger condition:** Any holder of `deploy` on a local Ansible or Helm repository sends one form with an endless run
  of small, empty or unknown parts.
- **Impact:** One request holds a handler, a memory slot and bandwidth past the repository's upload limit. Nothing is
  stored, no data is exposed.
- **Fix recommendation:** Wrap the body in `Bound` before `multipart.NewReader`, limit the number of parts to a small
  constant, and refuse repeated `sha256` parts and unknown parts above the form's allowance.
- **Regression test:** `internal/formats/ansible` and `internal/formats/helm`: a generated reader that yields empty parts
  is refused after a fixed number of bytes or parts.
- **Dependencies:** SEC-033 is the same flaw in PyPI; one shared bounded multipart reader serves the three. H-322 covers
  only slow requests that hold memory slots. The npm publish body was not checked against this pattern.

### SEC-056: An `http://` STS endpoint is accepted without the opt-in the S3 endpoint needs

- **Severity / CWE:** Low / CWE-319
- **Status:** Confirmed
- **Module:** Stored content and file serving
- **Location:** `internal/config/storage_connections.go:74-75`; `internal/config/backup.go:121,198`;
  `internal/config/storage.go:582` (`checkEndpointURL`); used in `internal/blob/s3/credentials.go:73-84`
- **Description:** `endpoint` must be https unless `allow_insecure_endpoint` is set. `sts_endpoint` is checked only for
  user information and is then used as the STS base URL.
- **Trigger condition:** An operator configures an `http://` STS endpoint together with web identity or a role. No API
  user can trigger it.
- **Impact:** A party on the network path reads the service-account token sent to STS and the temporary S3 credentials
  in the answer. The configuration check gives no warning.
- **Fix recommendation:** `checkEndpointURL(r, key+" sts_endpoint", c.STSEndpoint, c.AllowInsecureEndpoint)` when the
  value is set, also for the backup source connections and the backup target.
- **Regression test:** `internal/config`: an http `sts_endpoint` is refused without the opt-in in all three places and
  accepted with it.
- **Dependencies:** none.

### SEC-057: Multipart and encrypted writes are recorded as verified although the uploaded bytes were not compared with the ingest digest

- **Severity / CWE:** Info / CWE-354
- **Status:** Confirmed in the code
- **Module:** Stored content and file serving
- **Location:** `internal/blob/transfer.go:191` and after (`putMultipart`, `uploadPart`, `sendChecksum`, `putOn`);
  `internal/blob/sealedwrite.go:82-107` (`putSealed`); `internal/blob/connections.go:169-174` (`Verifies`)
- **Description:** The SHA-256 is computed when the body is spooled. The upload reads the spool file a second time and
  sends a checksum of that second read, which is never compared with the first. The copy is still recorded as verified.
  A single `PutObject` on a plain connection is not affected, because it sends the ingest digest.
- **Trigger condition:** The spool file changes on disk between hashing and upload, through a disk fault or another
  process with the same user ID. No API user can cause it.
- **Impact:** A damaged object is recorded as verified. A drain may rely on that mark when it removes other copies.
  Verified downloads and the scrub still detect the damage.
- **Fix recommendation:** Hash the plaintext again during the upload pass and abort before `CompleteMultipart` when it
  differs from the ingest digest. For a sealed single part, compare before sending.
- **Regression test:** `internal/blob`: change the spool file after ingest and before the upload; the multipart and the
  sealed write fail and no verified copy is recorded.
- **Dependencies:** none.

## Asymmetric cryptography in use

The owner's policy for this review: no RSA, post-quantum schemes where possible. Every asymmetric use a reviewer met in
non-test code is listed here, with its class: **own** (Quader generates or chooses the key or the algorithm: a policy
matter), **third-party** (Quader verifies or presents material whose ecosystem dictates the algorithm), **test** (a test
helper; whether production code imports it is said). Module 11 consolidates the table and turns the class `own` into
findings.

| Module | Where | Algorithm | Purpose | Class |
|---|---|---|---|---|
| Authentication | `internal/auth/jws/verify.go:38-49,62,87-88,129,131`; `internal/auth/jws/jwk.go:185,197-218` | RS256/384/512, PS256/384/512 (minimum 2048 bits) | Verifies ID tokens of identity providers and tokens of CI issuers | third-party |
| Authentication | `internal/config/login.go:112,174` | allow-list of `allowed_signing_algs`; Quader's own default is `["RS256","PS256","ES256"]` | A provider without the setting accepts RSA | own (the default) |
| Authentication | `internal/auth/oidc/securitykey.go:207-209`; `internal/config/login.go:412,427,436,482-486` | RSA PKCS #1 v1.5 (WebAuthn RS256, minimum 2048 bits) | Security key of the local administrator, declared in `auth.break_glass.security_keys` | own (admitting RSA is Quader's choice) |
| Authentication | `internal/clientcerts/parse.go:72,106,147,168` | RSA private keys accepted | Operator-uploaded client certificates presented to upstreams; stored sealed | third-party (the upstream's CA decides) |
| Authentication | `internal/auth/oidc/securitykeytest/authenticator.go:42-43` | `rsa.GenerateKey(2048)` | Test helper; not checked whether production code imports it | test |
| Authentication | `internal/auth/jws`, `internal/auth/ollamakey` and others | ES256, ES384, EdDSA/Ed25519 | Token verification, Ollama keys | third-party; not post-quantum either |
| Management API n–z | `internal/signing/keytype.go:23-25,30,35,58,94-106,152-153,164` | RSA 2048/3072/4096 import, RSA 3072 generated, PKCS #1 v1.5 with SHA-256 | The installation's signing identity (`internal/api/v1/signing_api.go:164-203,225`) | own |
| Management API n–z | `internal/repokeys/rsa.go:26,31-35,63,79-109`; `internal/api/v1/signing_keys.go:58-63,92-124` | RSA 4096 generated, 2048 to 8192 imported | apk repository signing key (abuild's format) | own key, algorithm forced by the ecosystem |
| Management API n–z | `internal/openpgp/secret.go:24,30-31,144-148`; `internal/openpgp/openpgp.go:45-46`; `internal/openpgp/certs.go:101-102`; `internal/openpgp/packets.go:91` | OpenPGP RSA: 3072 generated, import minimum 3072, upstream minimum 2048 | OpenPGP keys of repositories and of upstreams | own (generation and import) and third-party (upstream keys) |
| Management API n–z | `internal/formatdata/terraform/keys.go:71`; `internal/api/v1/terraform_keys.go:163` | OpenPGP RSA 3072, always | Terraform repository signing key (Terraform ≤ 1.5 compatibility, Q-TF-9) | own key, algorithm chosen for client compatibility |
| Management API n–z | `internal/proxy/upstream/source.go:329` | `rsa.SignPKCS1v15` (RS256) | JWT of a Google service account for an upstream | third-party (the provider's key format) |
| Management API n–z | `internal/formats/apk/adb/keys.go:22-24,107` | RSA 2048 to 16384 verification keys | apk signature verification | third-party |
| Management API n–z | `internal/signatures/scheme/rawkey/pki/certs.go:66-70` | RSA bounds for verified signatures | Artifact signature verification | third-party |
| OS formats | `internal/formats/apk/adb/sign.go:107`; `internal/repokeys/rsa.go:9,32,63` | RSA 4096 generated, 2048 to 8192 imported; v3 index signed with it | apk repository key. v2 forces RSA; v3 allows ECDSA P-256 (Q-APK-4 chose RSA) | own; forced for v2 only |
| OS formats | `internal/formats/apk/apkfile/signature.go:9,64-68,92,99-108`; `internal/formats/apk/apkindex/apkindex.go:13,312,336` | RSA PKCS #1 v1.5 over SHA-1, SHA-256, SHA-512 (verify); RSA with SHA-256 (sign, `.SIGN.RSA256.`) | apk v2 signatures and index signing; DSA refused (H-4027); SHA-1 only for upstreams that still sign `.SIGN.RSA.` | third-party (verify), own key with forced algorithm (sign) |
| OS formats | `internal/formats/apk/adb/sign.go:8,32,68-70`; `internal/formats/apk/adb/keys.go:8,110`; `internal/formats/apk/remote.go:5` | RSA PKCS #1 v1.5 with SHA-512, or ECDSA P-256 | apk v3 verification with the upstream's keys | third-party |
| OS formats | `internal/repokeys/rsa.go:10,126,182-183` | HMAC-SHA1 as PBKDF2 PRF | Import of an older PKCS #8 file; never written | own (import only, could be refused) |
| OS formats | `internal/repokeys/openpgp.go:18` | OpenPGP: generated keys are Ed25519; importing RSA is allowed | deb and rpm repository keys | own (not post-quantum; RSA import not forced) |
| OS formats | `internal/formatdata/terraform/keys.go:33,64-76,93`; `internal/formatdata/terraform/rotation.go:110` | OpenPGP RSA 3072; an imported key must be RSA of at least 3072 bits | Terraform provider signing key. The registry protocol's `gpg_public_keys` are RSA/DSA in practice (Q-TF-9); whether current Terraform and OpenTofu accept EdDSA keys was not verified | own key, algorithm largely forced |
| OS formats | `internal/formats/rpm/rpmfile/rpmfile.go:96-104` | RPM header signature tags DSA 267, RSA 268, SHA1 269 | Read and recorded only | third-party |
| OS formats | `internal/formats/rpm/remote.go:5,236-237,261`; `internal/formatdata/rpm/remote_parse.go:6,318`; `internal/formats/rpm/repodata/upstream.go:45-46` | SHA-1 as binding checksum | An rpm upstream's repodata and packages when it lists only `sha`/`sha1`; MD5 refused (Q-RPM-38) | third-party (old upstreams only; see SEC-040) |
| OS formats | `internal/formats/apk/apkfile/members.go:6,84` | SHA-1 | Identity of an apk v2 package (H-4025) | third-party (forced by apk v2) |
| OS formats | `internal/formats/deb/index/release.go:4,119`; `index/merge.go:7,45,93`; `index/packages.go:22,51` | MD5 (`MD5Sum`) | Compatibility field in `Release` and `Packages` (R-DEB-011); SHA256 beside it, by-hash serves SHA256/SHA512 only | own choice (could be dropped for modern apt) |
| OS formats | `internal/formatdata/deb/remote_descriptions.go:4,37` | MD5 (`Description-md5`) | apt's key for translated descriptions; no security boundary | third-party (forced) |
| OS formats | `internal/formats/conda/condapkg/record.go:19,167,217-220` | MD5 (`md5` member) | conda records list md5 beside sha256; no trust decision seen | third-party (forced) |
| OS formats | `internal/formats/terraform/git_pack.go:10,109,283` | SHA-1 | Git object and pack ids; no collision detection (H-3734) | third-party (forced by Git) |
| OS formats | `internal/formats/clamav/cvd/header.go:30,42-45,73` | MD5 and the legacy RSA signature fields of a CVD header | Parsed here, verified elsewhere; H-1163 notes the legacy signature is checked, not the detached one | third-party (forced by the CVD format) |
| Stored content | `internal/blob/spool.go:463` | MD5, SHA-1 | Digest set offered to clients that ask for them; SHA-256 is the identity | third-party |
| Stored content | `internal/blob/spool_segment.go:30`; `internal/blob/transfer.go:325`; `internal/blob/conformance.go:147`; `internal/blob/scrub/repair.go:282,294`; `internal/blob/reconcile/copy.go:344` | MD5 | `Content-MD5` of writes to S3 stores without additional checksums (single parts, multipart parts, the start check's probes, repair and reconciliation copies) | third-party |
| Stored content | `internal/blob/blobtest/mem.go:170,179` | MD5 | ETag and `Content-MD5` of the in-memory S3 store; no production code imports it | test |
| Stored content | whole scope | none | No asymmetric algorithm in the module's scope; `internal/blob/failurecode.go` imports `crypto/tls` and `crypto/x509` only to classify connection errors | none |

## Documented gaps the review met again

Already written down in `docs/security` with an id; listed so that the fixing session does not report them as new.
They get no section of their own, except a gap of severity High (SEC-043).

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-544 (`ui-asset-store.md`) | `/ui/`, `/docs/` and `/auth/` carry no general rate-limit class (the login has its own limiters) | Low | `internal/api/v1/ratelimit.go:341-346` (`limitedPath`) |
| H-273 (`api-edge.md`) | A CORS preflight is answered before authentication and is not counted | Info | `internal/api/v1/cors.go:35-101` |
| H-322 (`api-edge.md`) | No whole-request read deadline; a body trickled under the stall timeout holds a slot | Low | `internal/httpserver/server.go:58,188-190` |
| H-41 (`roles-and-trust-boundaries.md`) | The ops listener serves `/metrics` without authentication by default (`metrics.auth: none`); no pprof or debug handler is registered | Low | `internal/httpserver/ops.go:27-30`, `internal/config/metrics.go:13` |
| H-210 (`login-and-sessions.md`) | Anyone who reaches the local login can keep the local administrator locked: every attempt is counted before name and password are compared (not with a declared security key) | Low | `internal/auth/oidc/breakglass.go:481-518,676-697`, `internal/api/login/login.go:236` |
| H-282 (`egress.md:377`) | The connection-test stream hands the caller the first 1 KiB and the headers (minus the sensitive ones) of a failed stage's response; `testUpstream` and `testRepositoryUpstream` are open to a project Owner. Reported as Suspicion: the callers and the egress policy's ordering were not read (modules 5, 9, 15) | Info | `internal/api/v1/conntest_stream.go:49-73`, `internal/outbound/probe.go` (`ExchangeBodyLimit`) |
| H-282, H-971 (`egress.md`) | The upstream test returns up to 1 KiB of an arbitrary admitted URL's answer to a project Owner (credential headers and known secrets redacted; 60 tests per hour per principal, a nil limiter admits everything). Second report of the row above, from the handler side; that the prober applies the egress policy was not verified here (module 9) | Low | `internal/api/v1/upstream_api.go:60-112`, `internal/repository/upstream.go:105-185`, `internal/outbound/conntest.go:57-68,320-340`, `internal/outbound/probe.go:214` |
| H-2434 (`object-store-connections.md`) | The security administrator (`settings:read` without `content:metadata-read`) reads project, repository and path of damaged blobs and storage findings; the sibling image-scan view withholds such names | Info | `internal/api/v1/storage_damaged_api.go:57-106,170-189`, `internal/api/v1/storage_history_api.go:208-292` |
| H-4066 (`docs/spec/formats/cargo.md`) | The Cargo index line takes its dependencies from the publish JSON, not from the crate's `Cargo.toml`: the resolver and a reviewer of the archive see different dependencies | Low | `internal/formats/cargo/index/publish.go:19,89-90`, `internal/formats/cargo/publish.go` |
| H-334 (`nuget-publish.md`) | A NuGet push (and symbol push) is spooled and its archive parsed before the permission on the declared id is decided; inherent to the protocol | Low | `internal/formats/nuget/handlers_publish.go:40-60`, `handlers_symbols.go` |
| H-2720 (`docs/spec/identity-and-authentication.md`) | npm's login routes tell an anonymous caller whether a repository key exists (identity routes skip the coarse check, the lookup answers 404 for a missing key) | Low | `internal/api/dispatch/dispatcher.go:458`, `internal/formats/npm/routes.go:110-116,143-144` |
| H-40 (`egress.md`) | Through an outbound proxy the target is checked by Quader's own name resolution only; the proxy resolves again, and the dial-time hook sees only the proxy's address. With DNS that answers Quader and the proxy differently, the deny list, the allow list and the generic remote's private-address refusal are bypassed for whatever the proxy reaches | Medium | `internal/outbound/factory.go:512-557` (`checkedProxy`) |

## Checked and found sound

One line per defence the review read and found to hold, so that a later review starts from it.

| Module | Defence | Where |
|---|---|---|
| HTTP edge | Forwarding headers: one configured header family, right-most-untrusted walk, read only from a trusted peer, `/0` refused | `internal/httpserver/clientaddr.go` |
| HTTP edge | Host handling: ASCII-only host parsing, 421 on a foreign host, links built from the configured base URL | `internal/httpserver/endpoint.go` |
| HTTP edge | CORS: exact-origin list, never `Allow-Credentials` | `internal/api/v1/cors.go` |
| HTTP edge | CSRF: constant-time token plus Origin / `Sec-Fetch-Site` on unsafe methods of a session; JSON API requires `application/json` | `internal/auth/session/csrf.go`, `internal/auth/stage.go`, `internal/api/v1/decode.go` |
| HTTP edge | Cookies: `__Host-` prefix, Secure, HttpOnly, SameSite; never accepted below `/v2/` | `internal/auth/session/cookie.go` |
| HTTP edge | Login page: `html/template`, `default-src 'none'`, `frame-ancestors 'none'` | `internal/api/login/page.go` |
| HTTP edge | Open redirects: `SafeReturnTo` (must start `/ui/`, no `//`, no backslash) | `internal/auth/oidc/service.go`, `internal/webui/webui.go` |
| HTTP edge | Served user content: sandbox CSP, nosniff, attachment and CORP re-applied at `WriteHeader`; directory index escapes names | `internal/httpserver/content/content.go`, `internal/api/rawfiles/index.go` |
| HTTP edge | Avatar: sniffed type, pixel bounds before decode, 1 MiB cap, decode timeout, re-encode to PNG | `internal/avatar/process.go` |
| HTTP edge | Status badge: SVG from fixed tables, text escaped, no request value reaches the markup | `internal/statusbadge/render.go` |
| HTTP edge | Path handling: one decode of the escaped path, `CleanPath` before authorization | `internal/api/dispatch/dispatcher.go`, `internal/api/v1/path.go` |
| HTTP edge | Request and panic logs pass the scrubber (tokens, link tokens, CLI poll secret, grant signature) | `internal/observability/redact.go` |
| Authentication | Token secrets: 256 bits from `crypto/rand`, stored only as SHA-256, checksum check before any lookup | `internal/auth/token/format.go`, `validate.go` |
| Authentication | A token never mints a broader one (`Within(parent)`, same type and owner, CI tokens create nothing) | `internal/auth/token/service.go`, `internal/auth/scope/scope.go` |
| Authentication | Token list, read, revoke and rotate: no IDOR (owner forced without `tokens:read`, 404 for hidden tokens) | `internal/api/v1/tokens_api.go` |
| Authentication | A present but invalid credential never falls through to the cookie or to anonymous; Basic parsing | `internal/auth/stage.go` |
| Authentication | Sessions: new 32-byte secret at every sign-in and re-authentication, hash-only storage | `internal/auth/session/store.go` |
| Authentication | OIDC flow: state, nonce, PKCE S256, `redirect_uri` from `server.base_url`, RFC 9207 issuer check, browser binding cookie | `internal/auth/oidc/flow.go`, `flowcookie.go` |
| Authentication | ID token: algorithm allow-list, `iss`, `aud`/`azp`, time claims, nonce in constant time; `none` and HMAC never verify; `jku`/`x5u`/`jwk` not read | `internal/auth/oidc/idtoken.go`, `internal/auth/jws/verify.go` |
| Authentication | Local administrator password: Argon2id with enforced floors, constant-time comparison, verification always runs | `internal/auth/oidc/argon.go`, `breakglass.go` |
| Authentication | Registry tokens: HMAC checked before parsing, keys by HKDF with the installation's incarnation, bound to endpoint, lifetime and a live token | `internal/auth/registrytoken/token.go` |
| Authentication | Download and upload grants: MAC over host, path, expiry and token ID, separate keys per kind, token validated again per request | `internal/auth/downloadgrant/grant.go`, `internal/auth/grant.go` |
| Authentication | CLI login: secrets and codes hashed, lookups filter by kind, single use, loopback-only redirect with PKCE, approval needs a UI session (H-15, H-20, H-3654 documented) | `internal/auth/clilogin/*.go`, `internal/api/v1/cli_login_api.go` |
| Authentication | Scan listener: one credential per route kind, path read in both escapings | `internal/auth/scan.go` |
| Authentication | SCIM: only the connector's service-account token, cannot reach the local administrator (its power over role holders is H-2730) | `internal/scim/service.go`, `internal/auth/principal/scim.go` |
| Authentication | Technical and upload tokens: creation confined to administrator, project Owner or the account's own token; fixed scope | `internal/api/v1/technical_tokens_api.go`, `upload_tokens_api.go` |
| Authorization | Deny by default; an unknown repository is refused before any lookup | `internal/authz/decide.go` (`evaluateWith`, `refusal`) |
| Authorization | A stale or unconfirmed index fails closed (503/412), never allows | `internal/authz/wait.go`, `engine.go` |
| Authorization | Valkey carries no authority: `ApplyChange` discards the payload, `hintLoop` reads epochs from PostgreSQL | `internal/authz/engine.go` |
| Authorization | An undeclared operation is denied; project-role and delegate admission errors mean "not admitted" | `internal/api/v1/authorize.go` |
| Authorization | A token exercises roles only with `admin: true` and an admin owner | `internal/authz/decide.go` (`capabilities`), `project_role.go` |
| Authorization | Role bindings need `roles:write`; CI, Bastion, level principals, project accounts and auto-join groups refused under a row lock | `internal/authz/bindings.go` |
| Authorization | A project policy cannot leave its project (name from the path, key selectors bound under row locks, the index skips foreign accounts) | `internal/authz/store.go`, `validate.go`, `index.go` |
| Authorization | Delegated manager limits enforced under the policy lock (own entry, held actions only, never `manage`) | `internal/authz/delegate.go` |
| Authorization | Levels: project level needs `projects:write`, restricted levels `security-settings:write`, repository ≤ project, a raise asks for recent authentication | `internal/repository/visibility.go`, `internal/project/visibility.go` |
| Authorization | Virtual repositories: members of the own project or `upstream/<key>` only; each member decided on its own grants with the ceiling on the addressed repository | `internal/repository/validate_virtual.go`, `internal/authz/populate.go` |
| Authorization | Batch endpoints decide every entry; the project comes from the path; batch-get filters every key before the lookup | `internal/api/v1/repositories_batch_api.go`, `internal/repository/batch.go` |
| Authorization | Upstream secrets are write-only (`{"set": true}` or the reference); `credentialCheck` carries state only, for configuration readers | `internal/repository/remote.go`, `internal/api/v1/repositories_credential.go` |
| Authorization | Owner (Restricted) writes: no installation `secretRef`, kept credentials refused when hosts widen, proxy, client certificate and private addresses fixed, no weakening of the gates | `internal/repository/delegated.go`, `service.go` |
| Authorization | Names are ASCII-only with no case folding; reserved repository keys refused | `internal/qname/qname.go`, `internal/repository/key.go` |
| Authorization | Listing shapes and the compiled row filter follow `evaluateWith` | `internal/authz/visible.go`, `rows_compiled.go`, `internal/rowfilter/rowfilter.go` |
| Management API a–m | Item properties: the declared `action: read` is deliberate; `annotate` is decided on the path before anything changes, and for `recursive=true` on every item in the write transaction | `internal/files/properties.go:222-274` |
| Management API a–m | Copy, move, copy of a package version: read (delete for a move) per source item, deploy/overwrite per target path, quota; the job decides again per batch | `internal/files/copy.go` |
| Management API a–m | Cleanup rules, runs, marks: `manage` on the rule's repository with the hidden 404; instance rules admin-only; a run by id decided on its rule's repository | `internal/api/v1/cleanup_api.go` |
| Management API a–m | Audit API: `audit:read` on every operation, reads and exports audited before the first byte, CSV cells through `csvSafe` | `internal/api/v1/audit_api.go` |
| Management API a–m | Avatar upload: media type checked, body bounded, re-encoded as PNG, served only by a digest a user row names | `internal/avatar/store.go` |
| Management API a–m | File links: session-only create and reveal with recent authentication, `deploy` decided twice, secret hashed and sealed, revoke scoped by `(repoID, id)` | `internal/api/v1/file_links_api.go` |
| Management API a–m | Download-link settings and test: `settings:read\|write`, address validated by the host rule, If-Match | `internal/api/v1/download_links_api.go` |
| Management API a–m | Delivery rules, requests, download syncs: `manage` for writes, a reader sees only its own asks, every store call scoped by the path repository's id | `internal/api/v1/delivery_requests_api.go` |
| Management API a–m | Mirror and cache: read-config / Owner / `manage` disjunction with the exposure ceiling and the hidden 404 | `internal/api/v1/mirror_api.go` |
| Management API a–m | Deb coordinates and deprecation: read decided before the lookup, deploy/delete per package plus ownership in the write transaction | `internal/api/v1/deprecation_api.go` |
| Management API a–m | Public docs, contents, dependents, documentation search: resolved through the caller's package scope, HTML through the README sanitiser, queries bounded | `internal/api/v1/ansible_docs.go` |
| Management API a–m | Malware finds and blob verdict: per-repository read scope; a verdict is 404 unless a readable repository holds the blob; releases need triage plus metadata read | `internal/api/v1/malware_api.go` |
| Management API a–m | Limit assignments apart from SEC-016: a rule matched to the path's place (`samePlace`), `Capped` set server-side for non-instance writers | `internal/api/v1/limits_api.go` |
| Management API a–m | Endpoints and exposure rules: `endpoints:read\|write` with recent authentication on writes, `name` and `repository` immutable on patch | `internal/api/v1/endpoints_api.go` |
| Management API a–m | Backups, encryption, migration status: read-only, `settings:read`, key ids and run rows only | `internal/api/v1/backups_api.go` |
| Management API n–z | Every operation passes `Server.authorize`; an undeclared operation is denied; CI tokens refused outside admitted operations | `internal/api/v1/authorize.go` |
| Management API n–z | `settings:write` is held by the role `admin` only; support bundles, cache flush, `resumeDeletions`, `purgeTrash` are `role: admin` | `internal/authz/roles.go`, `internal/api/v1/openapi.yaml` |
| Management API n–z | No private key leaves the API: signing identity, repository and Terraform keys answer public key, fingerprint, algorithm and bits only; import buffers are cleared | `internal/api/v1/signing_api.go`, `signing_keys.go`, `terraform_keys.go` |
| Management API n–z | Secrets answer as `{"set":true}` or a reference, never a value; URLs with userinfo are refused | `internal/repository/remote.go:337`, `validate_remote.go:258`, `internal/outboundproxies/proxies.go:138` |
| Management API n–z | `secretRef.file` is `<domain>/<name>` under `secrets_dir`, no traversal; its value goes only to a host under that domain | `internal/repository/secret_ref.go`, `internal/outboundproxies/snapshot.go:219-230` |
| Management API n–z | Storage connection views hold endpoint, bucket and credential source, no access keys | `internal/api/v1/storage_connections_api.go` |
| Management API n–z | Trash rows, restore and removal decided per path; a unit keeps its own repository (no cross-repository restore) | `internal/files/trash.go` |
| Management API n–z | Yank and deprecation decide `deploy` on a local repository, then the format decides the package | `internal/api/v1/yank_api.go`, `deprecation_api.go:114-154` |
| Management API n–z | Search filters repositories, packages, projects and file hits by the caller's scope before ranking and cutting | `internal/api/v1/search_api.go`, `search_items_api.go`, `internal/files/search.go` |
| Management API n–z | Vulnerability lists, detail, triage, export and summaries run through `report.Scope`; CSV cells pass `csvSafe` | `internal/api/v1/vulnerabilities_api.go`, `vulnerabilities_views_api.go` |
| Management API n–z | Setup snippets: base URL from configuration only, values quoted per shell, token never rendered server-side, output checked for token shape | `internal/api/v1/setup_snippets.go`, `setup_verify.go`, `setup_upstream.go` |
| Management API n–z | Upstream catalogue and README use the stored upstream of a readable remote; cursors are offsets, not URLs; markup through the README renderer | `internal/api/v1/upstream_catalogue_api.go`, `upstream_readme_api.go`, `internal/mirror/discover/page.go` |
| Management API n–z | Remote downloads looked up by `(id, repository)`; upstream excerpts withheld from non-managers | `internal/api/v1/remote_downloads_api.go` |
| Management API n–z | Status badges decide as the anonymous caller, one picture for every refusal, only the renderer's own bytes | `internal/api/v1/status_badges_api.go` |
| Management API n–z | Storage quota, Terraform docs, embedded icon and licence decided by sight, read scope or wiki scope; nosniff and sandbox CSP on embedded content | `internal/api/v1/storage_quota_api.go`, `terraform_docs.go`, `package_embedded_api.go` |
| Registry formats | Upload session binding: UUIDv4 id, scope of addressed repository + binding + principal, `deploy` decided again on every call | `internal/formathost/uploads.go`, `internal/uploads/service.go` |
| Registry formats | Session digest verification (incremental SHA-256, compared at close, sha256 only) and offset handling | `internal/uploads/finalize.go`, `append.go` |
| Registry formats | Session size, part, open-session and staged-byte bounds; quota admitted before the start | `internal/uploads/bound.go`, `held.go` |
| Registry formats | OCI cross-repository mount: source read decided as the caller, one 202 answer for missing or unreadable, registry-token pull check | `internal/formathost/ingest.go`, `internal/api/registry/enforce.go`, `internal/formats/oci/handlers_mount.go` |
| Registry formats | OCI name, tag and digest grammar and storage layout (no decoding, no traversal, reserved segments cannot collide) | `internal/formats/oci/{names,routes,paths}.go` |
| Registry formats | OCI manifest push: 4 MiB bound, memory charge, referenced blobs and children required under the name at the declared size, repeated in the transaction; a tag move needs overwrite | `internal/formats/oci/handlers_manifest.go` |
| Registry formats | Tag list, referrers and catalog filtered per item with scan budgets | `internal/formats/oci/handlers_tags.go`, `handlers_referrers.go`, `internal/api/registry/catalog.go` |
| Registry formats | OCI delete: authorized on the item path, ownership claim under the package lock, virtual refused | `internal/formats/oci/handlers_delete.go` |
| Registry formats | Upstream token handshake: realm host rule in the engine, scope taken from the request, token cache keyed by credential | `internal/proxy/authenticator.go`, `internal/formats/oci/remote_auth.go` |
| Registry formats | Upstream content: by-digest fills verified, a tag's body checked against the announced digest and media type | `internal/formats/oci/remote.go`, `internal/formats/ollama/remote_handlers.go` |
| Registry formats | Upstream URL building: every segment escaped; `.`, `..`, NUL and backslash refused | `internal/upstreamurl` |
| Registry formats | Hugging Face id, revision and file-path grammar; `.git` segments refused; the upstream's `sha` validated | `internal/formats/huggingface/{names,commit,remote}.go` |
| Registry formats | Hugging Face virtual resolution: read authorized on the virtual repository and per member; writes only to a local deployment target | `internal/formats/huggingface/virtual.go` |
| Registry formats | Xet token and session binding: registry-token form with a ceiling, upload id bound to the model by a keyed hash | `internal/formats/huggingface/xet_token.go`, `internal/api/dispatch/dispatcher.go` |
| Registry formats | Helm: bounded tar.gz reader, nothing unpacked, YAML node budget, hand-escaped index, provenance bound to the archive digest | `internal/formats/chartarchive/chartarchive.go`, `internal/formats/helm/{chart/reader,index/write,upload,upload_prov}.go` |
| Language formats | Per-package authorization on every publish, unpublish, yank, dist-tag, relist and delete, ownership claimed again in the commit transaction | `internal/formats/{npm/publish,npm/handlers_unpublish,npm/handlers_disttags,pypi/upload,pypi/yank,cargo/publish,cargo/yank,go/upload,maven/upload,nuget/handlers_publish,nuget/handlers_delete}.go` |
| Language formats | Reads and lists filtered per caller (`Authorize`, `PathsAllowed`, `ReadScope`), search included | `internal/formats/nuget/{handlers_search,documents}.go`, `go/handlers_local.go`, `pypi/handlers_local.go`, `npm/search.go` |
| Language formats | npm publish JSON: streaming scanner with a metadata budget, depth 64, at most 4 attachments, base64 streamed to the spool | `internal/formats/npm/publish/scan.go` |
| Language formats | NuGet archive: own central-directory scan cross-checked against `archive/zip`, case-fold duplicates refused, ratio, size and total-read caps before inflation | `internal/formats/nuget/nupkg/nupkg.go` |
| Language formats | Go module zip (500 MiB, 10,000 entries, ratio 1000) and PDB parsing bounds | `internal/formats/go/modzip/modzip.go`, `internal/formats/nuget/symbols/pdb.go` |
| Language formats | No archive is extracted to disk; no `os`, `os/exec` or `path/filepath` import anywhere in the module's scope | grep |
| Language formats | XML (POM, maven-metadata, nuspec, JAR descriptors) through the bounded, DTD-free reader | `internal/formats/untrusted`, `maven/pom/pom.go`, `nuget/nuspec/nuspec.go` |
| Language formats | Name and path validation: Go `!` escaping with case-confusion refusal, NuGet ids and reserved dot-segments, Maven segments, npm names, symbol keys | `go/modpath/modpath.go`, `nuget/id/id.go`, `maven2/layout/layout.go`, `npm/name/name.go` |
| Language formats | Version immutability and tombstones | `npm/publish.go`, `pypi/upload.go`, `maven/upload.go`, `cargo/publish.go`, `go/upload.go`, `nuget/handlers_publish.go` |
| Language formats | Client digests verified or replaced by server-computed ones; Go: h1 proven by the sumdb | `npm/manifest/stored.go`, `pypi/upload.go` (`checkDigests`), `maven/handlers_local.go`, `go/remote_fill.go`, `go/verify.go` |
| Language formats | Go sumdb relay: database name from repository settings only, private modules never reach the database, tile paths refuse `..` | `internal/formats/go/relay.go`, `go/sumdb.go` |
| Language formats | Upstream-named addresses (NuGet service index, registration pages, `packageContent`, PyPI file URLs, Cargo `dl`) shape-checked here and host-checked by the engine | `nuget/remote/discovery.go`, `nuget/remote.go`, `internal/proxy/upstream/client.go` |
| Language formats | Served links come from the endpoint's base URL, never the Host header | `nuget/index.go`, `npm/remote/rewrite.go` |
| Language formats | PyPI simple HTML escapes every upstream value and hex-validates digests | `internal/formats/pypi/index/{index,parse}.go` |
| Language formats | Every `io.ReadAll` in scope sits behind a `LimitReader`, `MaxBytesReader` or a size-checked `SectionReader`; relayed upstream content types get the sandbox CSP and nosniff wrapper (the comment at `npm/handlers_audit.go`, "a volatile route has no content wrapper", is stale) | `internal/formats/serve.go:64-70` |
| OS formats | deb control parsing and rendering: strict deb822, validated again on write, no field injection into `Packages`/`Release` | `internal/formats/deb/control/parse.go` |
| OS formats | deb package reader: bounded ar/tar, control at most 16 MiB, ratio and entry limits, never extracted | `internal/formats/deb/debfile/debfile.go` |
| OS formats | deb upload: identity grammar, then `Authorize` on name, version and path, ownership, shadow check | `internal/formats/deb/handlers_upload.go` |
| OS formats | deb remote trust chain: `InRelease` and `Release.gpg` verified, fail closed, anti-rollback date, index SHA-256 against the release, by-hash SHA256/SHA512 only | `internal/formats/deb/remote.go` |
| OS formats | rpm header parser: size checked before allocation, entry bounds, overlap and duplicate tags refused, payload never read | `internal/formats/rpm/rpmfile/header.go` |
| OS formats | rpm repodata rendering: escaping, control characters refused in identifiers | `internal/formats/rpm/repodata/render.go` |
| OS formats | rpm upstream XML: no DTD, strict decoder, token, element and depth limits, relative locations only, MD5 refused | `internal/formats/rpm/repodata/stream.go` |
| OS formats | apk v2 reader and `APKINDEX`: bounded members, datahash verified, index values only from line-split sources (no newline injection) | `internal/formats/apk/apkfile/apkfile.go` |
| OS formats | apk and conda uploads authorize name, version and path before the body, unconditionally | `internal/formats/apk/upload.go`, `internal/formats/conda/upload.go` |
| OS formats | conda package reader: exactly three stored zip members, bounded info tar, identity checked against file name and path | `internal/formats/conda/condapkg/package.go` |
| OS formats | Ansible archive reader (contained links, name cleaning, every member's SHA-256 against `FILES.json`) and YAML handling (anchors, aliases and tags refused) | `internal/formats/ansible/collection/{archive,runtime}.go` |
| OS formats | Ansible doc markup: everything HTML-escaped, http/https links only, bounded nesting, no template execution | `internal/formats/ansible/docgen/markup.go` |
| OS formats | Terraform source locations (strict validators, `file:` refused, credentials stripped, checksum binding), pack object verification, provider zip and multipart bounds | `internal/formats/terraform/{module_location,provider_zip}.go` |
| OS formats | Central path cleaning, panic recovery and download headers in front of every format route; generic remote redirects limited to same-origin hops with read authorization per hop | `internal/formats/{route,serve}.go`, `internal/formats/generic/names.go` |
| Outbound | No server-side HTTP client outside the factory; the exceptions are OTLP (H-53), pod links, and the database and Valkey dialers | `internal/outbound/factory.go` |
| Outbound | The egress policy runs at dial time on the resolved literal: IPv4-mapped, zoned, NAT64, 0.0.0.0/8 and metadata addresses; decimal or octal hosts end as literals in the same check | `internal/outbound/policy.go` |
| Outbound | Connection tests copy the factory client (`rt.again()`): the same `Control` hook, proxy selector and trust store | `internal/outbound/conntest.go` |
| Outbound | No switch for TLS verification; minimum TLS 1.2; custom CAs only from the administrator's configuration | `internal/outbound/factory.go`, `internal/config/outbound.go` |
| Outbound | Redirects: hop limit, https to http refused, `Authorization` and custom headers stripped per hop and added again only for the origin, `sendCredentials` hosts or `forwardAuthOnRedirect`; a request with a credential in the body follows none | `internal/outbound/hop.go` |
| Outbound | Token realm: `Engine.token()` calls `Client.Allowed(realm)`, which refuses an http realm of an https upstream before sending; the signed value is applied only on `sameOrigin` (this answers the Suspicion SEC-032: the engine refuses the scheme change) | `internal/proxy/authenticator.go`, `internal/proxy/upstream/client.go` |
| Outbound | URLs from upstream documents (URL map, token realms, Go checksum database base, catalogue reads) pass `Allowed` or `AllowedMirror` before sending; mirror hosts get no credential and same-host redirects only | `internal/proxy/{fetch,query,get,catalogue_upstream}.go` |
| Outbound | Upstream URL validation (http/https, no userinfo, query or fragment) and path joining | `internal/repository/validate_remote.go`, `internal/upstreamurl/upstreamurl.go` |
| Outbound | Custom headers: token names, no CR/LF/NUL, framing and hop headers refused | `internal/repository/validate_headers.go` |
| Outbound | Owner restrictions on a remote (no `secretRef`, no proxy mode, no source network, no private addresses, no client certificate) and the kept-password rule | `internal/repository/delegated.go` |
| Outbound | SSH sources: host key pinned, no trust on first use, `@cert-authority`, `@revoked`, hashed and wildcard entries refused, dialed through the policy dialer | `internal/outbound/ssh.go`, `internal/repository/remote_sources.go` |
| Outbound | Cache keys built from the same inputs as the upstream request, not from client headers; token cache by repository, version, realm and credential fingerprint; no wholesale passthrough of upstream headers | `internal/proxy/fetch.go`, `internal/proxy/authenticator.go` |
| Outbound | Size and time bounds: 64 KiB token answers, 32 MiB discovery, artifact limits, a 64 KiB tail withheld until the digest check | `internal/proxy/integrity.go`, `internal/proxy/get.go` |
| Outbound | Dependency-confusion guard: claims drop non-claiming members, the automatic claim runs at first publish and copy for every format with names, `ShadowCheck` fails closed without `manage`, configuration changes need a constant-time confirmation token over the exact name set (residual: SEC-046) | `internal/repository/{routing,shadowing}.go`, `internal/virtual/shadow.go` |
| Outbound | Upstream test: central authorization (`repositories:write-config` or Owner), rate limit per principal, token-login body concealed | `internal/api/v1/upstream_api.go`, `internal/proxy/upstream/probe.go` |
| Stored content | Encrypted segments: AES-256-GCM per segment; truncation, reordering and swapping refused, nothing released before authentication | `internal/blob/blobcrypt/read.go` |
| Stored content | A random data key per object, HKDF subkeys, a wrap bound to its key id with a commitment | `internal/blob/blobcrypt/record.go` |
| Stored content | Storage-key creation, export, import and destruction | `internal/blob/keys/{draw,export,destroy}.go` |
| Stored content | Plaintext objects refused on encrypted connections, encrypted records refused on plain ones | `internal/blob/{sealedonly,sealedread}.go` |
| Stored content | Object keys built only from validated digests, never from user paths | `internal/blob/key.go` |
| Stored content | Whole downloads verified, the end held back until the digest matches | `internal/blob/download.go` |
| Stored content | Spool files: private mode, random names, removal on every path | `internal/blob/spool.go` |
| Stored content | Garbage collection, orphan sweep and drain claim under the blob lock; a drain confirms a verified survivor first | `internal/blob/{gc,sweep}.go`, `internal/blob/reconcile/drain.go` |
| Stored content | S3 client: TLS, credential sources, presigned URLs without user-controlled parameters (apart from SEC-056) | `internal/blob/s3/{client,credentials}.go` |
| Stored content | Served files: closed content-type table without active types, `nosniff`, disposition, range parsing | `internal/items/content_types.go`, `internal/httpserver/content/content.go` |
| Stored content | File links: random secret, only its hash stored, one refusal for every failure, revoked with the file | `internal/filelinks/filelinks.go`, `internal/api/rawfiles/link.go` |
| Stored content | Download links and host handover: signed, scoped, expiring | `internal/downloadlinks/{links,handover,hosts}.go` |
| Stored content | Deploy by checksum and cross-repository mounts accept only SHA-256 and only sources the caller could download | `internal/files/deploy_checksum.go`, `internal/formathost/ingest.go` |
| Stored content | Download limits keyed on the authenticated subject, atomic admission, saturating sums; cleanup re-evaluates under the package lock | `internal/limits/{engine,subject}.go`, `internal/cleanup/run.go` |
| Stored content | Offline tool path safety, README sanitiser, reserved property namespaces | `internal/blob/offline/{names,pull}.go`, `internal/packages/readme/render.go`, `internal/properties` |

## Not reviewed / limits of the review

Nothing was built, run or tested; every statement rests on reading the code. Browser behaviour (SEC-002) rests on the
standards, not on a test.

| Module | Not read | Why |
|---|---|---|
| HTTP edge | `internal/httpserver/{conncap,accept,routetable,memory,cgroup,kernelwriter,linger*}.go`, `tls.go` after line 165, `link_tls.go` after line 60; `internal/api/dispatch/{files,files_read,handover,errors}.go`; `internal/avatar/{store,orient}.go`; `internal/docsite/docsite.go`; `internal/wellknown/reconcile.go`; `internal/api/v1/decode.go:200-375` | time; taken as transport or neighbouring scope |
| Authentication | Skimmed or partly read: `internal/auth/session/{end.go from line 300,standing.go,cleanup.go}`; `internal/auth/oidc/breakglass_ledger.go`; `internal/auth/token/{technical,bastion,settings,tasks,lastused,journal_replay}.go`; `internal/auth/principal/{serviceaccounts,repoaccounts,projectaccounts,store,dormancy,journal_replay*,claimstate,suggest}.go`; `internal/scim/{patch,protocol,discovery}.go`; `internal/clientcerts/{store,reseal}.go`; `internal/auth/registrytoken/{challenge,blob,scan,xet}.go`; `internal/auth/{standing,explain_subject,ci_principals}.go` | time |
| Authentication | Inbound client-certificate authentication (`internal/auth/certificate.go`): the chain comes from the TLS handshake, the subject is the name; no user mapping or revocation list was found in the code read, and the listener's TLS configuration was not read. `internal/clientcerts` is the store of *outbound* client certificates | outside the module's scope; module 11 reads the TLS configuration |
| Authentication | The connect flow's domain (`internal/ci/account`) and the route dispatcher behind `DownloadGrantRoute` | modules 15 and 1 |
| Authorization | `internal/authz/{exposure*,ci,ci_scope,ownership_ci,reach,reach_package,holders,grants_of,explain,journal_replay*,declared,reservation,policy_list*,pattern,selector,path_*,audit,catchup}.go`: not read or skimmed; the CI and exposure logic only where `decide.go` calls it | time |
| Authorization | `internal/repository/{routing,claims,shadowing,upstream_*,validate_remote,validate_mirror,remote_sources,reservations,delete,reader,journal_replay*}.go` and the per-format `validate_*.go`; `internal/project/{lookup,journal_replay,service}.go` (the principal prefix lookup is documented as H-392 / H-2790) | routing, remote and mirror, not access decisions; time |
| Authorization | Handlers that decide for themselves outside the module's files: `storage_quota_api.go`, `upstream_repositories_api.go`, `repositories_quick_setup_api.go`, item properties, technical-token creation. `patchItemProperties` / `deleteItemProperties` declare `action: read`; whether the handler then requires `annotate` is not verified (handed to module 4) | other modules |
| Authorization | Equivalence of the PostgreSQL functions `readable_packages` / `row_readable` (migration 00193) with the Go decision | SQL not read; module 16 |
| Management API a–m | `internal/api/v1/document.go`; the rendering helpers of `ansible_docs.go` (lines 380-455, 565-955); `backups_api.go` after line 260 | no request input or response mapping only |
| Management API a–m | `index_state.go`: the `waitFor` long poll is open to every reader (anonymous on a public repository); the wait behind `IndexStateService.Wait` was not traced, so resource holding by many anonymous waiters is unassessed | time |
| Management API a–m | `GetMalwareSignatures` (`malware_member.go`, public) shows the scanner's engine and signature versions to anonymous callers; the code comment calls this intended (Q-MAL-132), the spec was not checked | not checked |
| Management API a–m | Whether audit rows hold secrets (only the read side is in this module); callee packages spot-checked only: `internal/remotecuration/*`, `internal/downloadlinks`, the entropy of file-link secrets, `internal/outbound` policy ordering, `packageScope` / `anonymousGate` | modules 9, 10, 13 |
| Management API n–z | Support bundle contents: the redaction in `internal/support/redact.go` was skimmed, not traced per collected file; it is pattern-based | module 13 |
| Management API n–z | `internal/sysstate` rules behind log-level override, banner and maintenance (only the handlers were read); banner text rendering in the web client | modules 13, 17 |
| Management API n–z | Helper files read partly or not at all: `signatures_{covering,receipt,versionlist,gate_members,gate_platforms,services}.go`, `signatures_views.go:1-330,510-730`, `signatures_gate.go:1-255`, `signatures_gate_releases.go:200-443`, `usage_api.go:700-1020`, `patch.go`, `store.go`, `services.go:1-114`, `setup_facts.go`, the bodies of `storage_history_api.go` and `storage_overview_api.go`, `system_deletions_api.go`, `system_proxy_offline_api.go`, `oci_settings_api.go`, `ollama_remote_key.go` (non-public half) | time |
| Management API n–z | The cost of a 1024-byte `pathGlob` with many `**` as a PostgreSQL pattern in item search | not analysed; module 16 |
| Management API n–z | Four of 628 operations were missing from the reviewer's permission table (a different YAML layout) and were not identified | tooling |
| Registry formats | `internal/formats/oci/{remote_handlers,exposure,copy,move,restore,signatures*,mirror*}.go`, the rest of `virtual_read.go`, `manifest/config.go`; `internal/formats/ollama/{virtual,remote,held,delete,move,restore}.go`; `internal/formats/huggingface/{listing,preupload,refs_write}.go`, the `xet/` parser package, the rest of `local.go` and `repos.go`; `internal/formats/helm/{handlers_local,handlers_virtual,handlers_remote,remote_fill,mirror,copy}.go` | time |
| Registry formats | The stores under `internal/formatdata/{oci,ollama}` beyond `ExistingItems`; `internal/uploads/{rows,fill,sealed,hashstate}.go` and `finalize.go` after line 200; `internal/formathost/{quota,remote,virtual,links}.go`; the top-level `internal/formats/*.go` contract beyond what the handlers call | time |
| Registry formats | The remote engine beyond `internal/proxy/authenticator.go` (redirect following, egress policy, `Authorization` on redirects) and the internals of `internal/formats/untrusted` were taken as given | modules 9, 17 |
| Language formats | Core mechanisms the conclusions rely on but that were not audited here: the authentication stage for NuGet API key, Cargo bare token and PyPI Basic; `Host.Authorize`; `Resolver().ShadowCheck`, claims and pin rules (the dependency-confusion guard); the `internal/proxy` host rule and size limits; the `Ingest` spool bound | modules 2, 3, 9, 10 |
| Language formats | npm: `tarball/tarball.go` beyond its limits, `merge/merge.go`, `handlers_virtual.go`, `handlers_audit_{local,ranges}.go`, `handlers_signatures.go`, `signatures.go`, `deploy.go`, `copy.go`, `hooks*.go`, `mirror*.go`, `catalogue*.go`, `semver/*`, `document/*`, `internal/formatdata/npm/*` | time |
| Language formats | NuGet: `nupkg/{scan,contents}.go`, `nuspec/nuspec.go` after line 140, `registration/*`, `search_{remote,virtual}.go`, `handlers_{remote,virtual}.go`, `virtual.go`, `merge/*`, `remote/catalog.go`, `remote_fill.go`, `hooks*.go`, `copy.go`, `vuln_*.go`, `handlers_embedded.go`, `version/*`, `internal/formatdata/nuget/*`; `docs/security/nuget-{remote,virtual,package-facts}.md` | time |
| Language formats | Go: `handlers_{remote,virtual}.go`, `virtual.go`, most of `verify.go`, `delete.go`, `copy.go`, `hooks.go`, `gomodfile/*`, `version/*`, the body of `modzip/modzip.go` | time |
| Language formats | PyPI, Maven, Cargo, searched for authorization calls and bounds only: `pypi/{handlers_remote,handlers_virtual,virtual,remote_yank,attestations,copy,hooks_remote}.go`, `pypi/pep440/*`; `maven/{handlers_remote,handlers_virtual,virtual,remote_fill,hooks,copy,signatures}.go`, `maven/jar/jar.go`, `maven2/version/*`; `cargo/crate/tomlscan.go`, `cargo/{remote_index,delete,copy,hooks}.go`, `cargo/semver/*` | time |
| Language formats | SQL in `internal/formatdata/{npm,nuget}` was not reviewed for injection | module 16 |
| OS formats | deb: `mirror.go`, `copy.go`, `hooks.go`, `handlers_{dists,local,virtual,keys}.go`, `remote_{gate,fill,reparse}.go`, `index/held.go`, `control/relations.go`, `version/`; `internal/formatdata/deb` beyond the first 330 lines of `remote_store.go` | time |
| OS formats | rpm: `handlers.go`, `handlers_virtual.go`, `exposed.go`, `remote_{snapshot,catalogue,probe}.go`, `repodata/merge.go`, `deps.go`, `files.go`, `signatures.go`, `keys/`; all of `internal/formatdata/rpm`. For `modules.yaml` (`repodata/attached.go:79`, `yaml.Unmarshal` into a struct, anchors not refused) the reviewer relied on yaml.v3's built-in alias limit without measuring | time |
| OS formats | apk: `routes.go`, `virtual.go`, `exposed.go`, `handlers_keys.go`, the rest of `adb/write.go`, the key parsing of `adb/keys.go`. conda: `delete.go`, `handlers_*.go`, `virtual.go`, `build.go`, `repodata/merge.go`, the reader side of `repodata/shards.go`, `condapkg/about.go`, the rest of `remote.go`; `internal/formatdata/conda` | time |
| OS formats | Ansible: `handlers_{local,remote,virtual}.go`, `remote.go`, `remote_docs.go`, `galaxydoc/`, `docgen/docgen.go`, `scan.go`, `changelog.go`, `fragments.go`, `roles.go`, `role_search.go`, `mirror.go`; all of `internal/formatdata/ansible` | time |
| OS formats | Terraform: `handlers.go`, `provider_{handlers,upload}.go`, `upload.go`, `archive.go`, `module_{repack,transcode}.go`, `virtual*.go`, `mirror_*.go`, `signatures.go`, `sums.go`, `hclread/`, `moduledoc/`, `format.go`; `providerdocs/` skimmed (fixed host `api.opentofu.org`); `internal/formatdata/terraform` beyond `keys.go`. Which keys verify an upstream provider's `SHA256SUMS` was not traced | time |
| OS formats | generic: `virtual.go`, `signatures.go`, `checksum.go`, `modulelayout.go`, `setup.go`; catalog: only the function list (`settings.go` validation unread); clamav: `handlers.go`, `hooks.go`, `format.go`, `cvd/levels.go` | time |
| OS formats | Not verified anywhere: whether background jobs in `internal/formatdata/*` recover panics; the verification internals of `internal/openpgp`; the remote engine's host allow-list (`internal/proxy`), assumed as the SSRF boundary for upstream-named URLs (conda `base_url`, Terraform `download_url` and module sources, deb and rpm locations); client-side claims (dnf, conda/rattler, ansible-galaxy) are reasoned, not run | modules 9, 11, 16 |
| Outbound | `internal/proxy/{engine,metadata,artifact,flight,slots,negative,background,probe,downloads}.go`, `offline/`, `invalidation/`: checked against `docs/security/remote-repositories.md` and by grep only; `internal/proxy/upstream/{secret_check,ratelimit,probe_body}.go` and `probe.go:520-721`; `internal/outbound/trust.go`; `internal/outboundproxies/{store,snapshot,reseal}.go` | time |
| Outbound | `internal/{remotecache,fills,cache}`: not read (grep found no outbound requests). `internal/mirror`: only `host.go`, `bounds.go`, the head of `policy.go` and `discover/page.go`. `internal/remotecuration`: only `queue/client.go`; H-1725 and H-1730 taken from the document | time |
| Outbound | `internal/virtual/{mcache,explain,types}.go`, `metadata.go:200-394`; `internal/repository/shadowing.go` after line 140, the body of `claims.go`, `pins.go`, `routing.go:470-840` | time |
| Outbound | The connection tests of the assistant's endpoint and of CI issuers (`internal/agent/endpointcheck.go`, `internal/ci/issuers_test_connection.go`); the rate limiter's behaviour when the key-value store is down | module 15; not checked |
| Stored content | `internal/items`: `restore`, `journal`, `journal_links`, `publish`, `publish_virtual`, `sidecars`, `stats`, `children`, `cursor`, `hooks`, `erase`, `referrers`, `copy_report`, the later parts of `search.go`, `commit.go` and `delete.go`. `internal/cleanup`: `marks`, `cachedtags`, `served`, `validate`, `model`, the rest of `service.go`. `internal/limits`: `errors`, `figures`, `metrics`, `model`, `store/names.go`, `usage/{cleanup,read}.go`, the rest of `store/store.go` and `usage/buffer.go` | scope too large to read whole; paths that take untrusted input or decide access came first |
| Stored content | `internal/packages`: the body of `view/service.go` (only its function list and access checks), `view/{current,images,latest,model,newest,order,prerelease}.go`, `runtimes`, `folds.go`, `packages.go`, `restored.go`, `dependents/fill.go` | time |
| Stored content | `internal/blob`: `record`, `startcheck`, `sql`, `errors`, `buffers`, `metrics`, `conformance*` (read for hash use only), `usagefold`, `gcjob`, `tables`, most of `copies.go`, the subpackages `verify`, `history`, `summary`, `object`; `reconcile` except `copy` and `drain`; `scrub` except `repair`; `offline/source.go`; `s3/{idle,journalstore}.go`, `s3/s3target`; `internal/downloadlinks/metrics.go` | time |
| Stored content | `docs/security/{stored-content-format,stored-content-keys,stored-content-visibility,download-links,object-store-connections}.md`: gap headings and keyword hits only, not compared with the code line by line | time |
