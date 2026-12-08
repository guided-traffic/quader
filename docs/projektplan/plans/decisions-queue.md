# Decision queue · the class B gaps, worked against main

> **State (2026-12-08):** D1 to D12 and every position that was decided are built (the record is in the spec and the git history of the former `promt.md`).
> **Open:** the positions parked as features, screened in [decisions-13-plus.md](decisions-13-plus.md) and
> [decisions-54-plus.md](decisions-54-plus.md): #29, #31, #33, #34, #37, the Java database of #41, #47 to #50, #76, #101, #110, #118,
> #120, #125, #126, #127, and W99-S of #99 ([w99-plan.md](w99-plan.md)). Every one of their gaps still has its heading on its
> `docs/spec` or `docs/security` page (checked 2026-12-08); a position is re-checked on `main` before it is presented. The sources
> named below under `.dev/` (the researches of 2026-11-28, `.dev/research/lhf/`) are not in the repository; the gaps they listed
> live on their pages.

Base: `main` at `1e29a0deb` (2026-11-29 10:23). For the orchestrator, who presents these to the owner **one at a time, in this order**.
Sources: section 2 ("Class B") of `.dev/research/lhf/g1.md` to `g4.md` and `.dev/research/lhf/b.json` (161 gaps, read on `a58d3aa5c`
on 2026-11-28); the plan's "Next todos" (`docs/projektplan/promt.md` lines 257–489); every gap's `H-` section on the security and spec
pages as of `1e29a0deb` (compared section by section with `a58d3aa5c`); the code.

How to read it:

- **Verified** means read by the planner in the code or on the page at `1e29a0deb`, with the place given (`path:line`, repository root).
  **Not verified** is named per decision and is the gap in the work, not a guess dressed as a fact.
- **Effort** is builder-days, spec, docs, tests and renders included. S = up to half a day, M = up to two days, L = more.
- The owner's standing rules are applied to every option: pre-alpha (no compatibility, no shims), the Bastion principles (read-only,
  token-only, smallest footprint), enterprise defaults sized generously, simple by default with details on demand, tests stay runnable
  (every option's test is one cheap tier, seconds, bytes of data), every format when one is discussed.
- **Order:** live security exposure first, ranked by who can exploit it (anonymous, any signed-in person, a holder of `deploy`, an
  administrator, whoever reads the infrastructure) and then by what it costs (confidentiality and integrity before availability); then
  data loss and wrong answers to clients; then operator burden; then polish. Inside a theme, a decision that others build on comes first.

## 0 · What is still open

Scope: the 161 class B gaps, plus what was named since: H-582, H-2006, the rests of H-2143 and H-766 (LHF-3), H-2459, the search
results' package tab that stacks at 1,440 px (no H-id), and H-404, which LHF-5 sent to this list too: **168 items**.

| State | Count |
|---|---|
| Closed, dropped from the queue | 4 |
| Narrowed since the research, a rest still open | 8 |
| Open as the research found them | 156 |
| **In the queue** (12 worked out, the rest one line each) | **164** items in 130 positions |

### Closed

| H-id | What closed it |
|---|---|
| H-2446 | `580d8eb8e` (Bastion Valkey P6): two deployments of one registration share the ceiling, the slots and the throughput. The heading is gone; what a caller of both deployments gets is H-2456. |
| H-2329 | `1e29a0deb`: a Bastion's generic file page carries its check's set and date (Q-BAS-493 (c)). The heading is gone. |
| H-404 | `9981ca3c3`, migration 00165: project and repository keys are `COLLATE "C"`. The rest is H-2459 (theme 4, #81). |
| H-1194 | **A decision, not a commit:** the owner confirmed Q-SIG-76 (a) on 2026-11-22 (`docs/spec/signatures.md:4775-4793`): a gate with "any anchor" includes the public Sigstore, with the warning sentence at the setting. The gap stands on its page as an accepted bound; its class B entry ("the owner's call") was stale. Presenting it again would reopen a choice he confirmed. |

### Narrowed since the research

| H-id | By | What is left |
|---|---|---|
| H-2449 | Valkey P2–P4, R-BAS-137 (`42c3e23c5`) | A Bastion without a Valkey of its own counts per replica; the card now says "limits per replica" or warns. |
| H-455 | Valkey P2, R-BAS-136 | The Valkey round trips per request; a flood no longer loads the main installation's Valkey. |
| H-389, H-2286, H-2356, H-2360 | Valkey P2–P4, as `.dev/bastion-valkey-plan.md:350` records | Live on every Bastion without its own Valkey. **Docs gap found:** the four pages do not carry the "narrowed" line the plan records (H-2449 and H-455 do). A docs-only fix. |
| H-2143 | LHF-3 | Only a version whose documentation state is `none` shows no changelog (`metadata.docs` has no changelog flag). |
| H-766 | LHF-3 | Only a holder of `manage` without `repositories:read-config` lacks the key and index panels. |

Text corrected since the research, substance unchanged (still open, in the queue): H-283 (now names the OCI and Debian merges as the live
part), H-280, H-987, H-1964 (its body is back under its heading), H-1480. Every other gap's section is byte-identical to the research's.

Of the 16 gaps "planned separately" for the Bastion's own Valkey: 1 closed (H-2446), 6 narrowed (H-2449, H-455, H-389, H-2286, H-2356,
H-2360), 5 untouched because they are about something else than where counters live (H-2284, H-2287, H-2288, H-2368, H-2369, as the plan
says), and 4 untouched that the plan did not name (H-2320, H-456, H-2270, the shared-bucket part of H-444). With a Bastion Valkey now
available, H-2270's own remedy (Q-BAS-302 (b), a counter per area in Valkey) has become buildable: theme 3, #57.

Other stale text found on the way (docs-only, not a decision): Q-HA-11 (`docs/spec/ha-and-helm.md:7271`), which H-79 cites, still
describes publishing to ghcr.io with signatures, while the release publishes `docker.io/guidedtraffic/quader` unsigned.

## 1 · The themes, in order

| # | Theme | Positions | Worked out |
|---|---|---|---|
| 1 | Access: who reads what, and whether a revocation holds | 30 | D1–D8 |
| 2 | Integrity of what Quader serves (supply chain) | 23 | D9–D12 |
| 3 | Availability under load and attack | 24 | – |
| 4 | Data loss and wrong answers to clients | 16 | – |
| 5 | Operator burden, cost and measurement | 15 | – |
| 6 | Product polish | 22 | – |

**The first decision: D1 · Who tells Quader that a person is external? (H-882).**

## 2 · The first twelve decisions

### D1 · Who tells Quader that a person is external? (H-882)

Theme 1. Gap: H-882 (`docs/security/visibility.md:187`).

**The question.** A company signs in its employees and its contractors through the same identity provider. Today every new person is
internal until an administrator marks them external, so a contractor reads every repository whose level is `internal` from the first
sign-in on. Should the identity provider's groups decide who is external, or does it stay an administrator's flag?

**Today (verified).**

- A first OIDC sign-in creates the user without naming the flag (`internal/auth/principal/provisioner.go:206`); the insert then takes the
  installation's `newUsersExternal` (`internal/meta/postgres/queries/identity.sql:63-71`), `false` by default (migration 00074).
- R-AUTH-044 (`docs/spec/identity-and-authentication.md:1528-1543`), the owner's rule of 2026-11-11 ("set by an administrator"): nothing
  else writes the flag, no identity-provider claim, no group sync, no SCIM attribute.
- The groups claim is already read at every sign-in (`internal/auth/oidc/claims.go:95`), and group sync has per-provider rules
  (`internal/config/login.go:57`, `70-84`): the hook exists.
- A dormant user is disabled after 90 days without a sign-in (`auth.users.dormancy_period`, `internal/config/auth_identity.go:15`).

**Options.**

| Option | What changes for users and operators | Effort | Risks, per case |
|---|---|---|---|
| (a) Keep it as decided on 2026-11-11 | An operator with externals sets `newUsersExternal: true` and marks every employee internal by hand, or accepts the window | 0 | The window between a contractor's first sign-in and the administrator's act is live on every installation that signs in externals through the company's provider |
| (b) `newUsersExternal: true` by default | Every new person sees nothing internal until marked internal | S | Every company without externals pays: its employees' first experience is an empty list; against simple by default |
| (c) A group rule per login provider: `auth.oidc.providers.<id>.external` with `groups: […]` (a member of any is external) and `all: false` (every user of that provider), applied at every sign-in | The identity provider's administrator decides, where contractors are already managed; Quader's administrator does nothing. A flag the provider sets is shown as set by it and is not editable by hand, as synced groups are | M (2 days) | A person moved out of the group keeps the old flag on personal tokens until their next interactive sign-in (bounded by the 90-day dormancy). A mistyped group name makes nobody external: the provider's admin page shows the rule's last match. Users created by SCIM take the installation default until their first sign-in |
| (d) Only a per-provider default (`new_users_external` per provider) | Externals who sign in through a provider of their own are external | M (1 day) | No help where guests sign in through the company's own tenant, the common case |

**Recommendation: (c).** It puts the fact where it is known and closes the window at the first sign-in instead of at an administrator's
next look; with no rule configured nothing changes, so the plain path stays as it is. `all: true` covers (d). It reverses one sentence
of the owner's rule of 2026-11-11 ("nothing else writes it"), and that has to be said to him as such.

**Depends on:** nothing.

**Verified:** the creation path, the default, R-AUTH-044's wording, the groups claim at sign-in. **Not verified:** which claims the common
providers send for guests (the groups claim is the portable route; a provider-specific guest claim was not checked).

### D2 · May a repository administrator send any mounted secret to a host of their choice? (H-281)

Theme 1. Gap: H-281 (`docs/security/data-and-secret-flow.md:444`).

**The question.** An operator mounts the tokens of several partner registries into one directory. Whoever may configure a remote
repository chooses both the upstream address and which mounted file to send, so they can send partner A's token to a host they control.
How is a mounted secret tied to the hosts it is meant for?

**Today (verified).**

- A reference is any plain file name under `config_as_code.secrets_dir` (default `/etc/quader/cac-secrets`,
  `internal/config/config_as_code.go:8`) or any variable `QUADER_CAC_*` (`internal/repository/remote.go:317-331`).
- The resolver reads it without regard to the repository or the host (`internal/proxy/upstream/secret.go:45-77`); the header is built in
  one place and the hop policy decides who receives it (`secret.go:127-129`; R-REPO-033: the origin and `extraHosts` with
  `sendCredentials`).
- The management API takes `{"secretRef": …}` for a project remote's password from a holder of `repositories:write-config`; a project
  Owner cannot name a reference (Q-REPO-127), and declared accounts of the project `upstream` are read from paths no reference can name
  (R-REPO-077, `docs/spec/repositories-and-proxy.md:2819`).

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) A folder per domain: a reference names `<domain>/<file>`, the file lies in `secrets_dir/<domain>/`, and the value goes only to a host equal to `<domain>` or below it (on a label boundary), checked at the save (422) and at every hop, redirects included (502). `QUADER_CAC_*` references go (a variable's name cannot carry the binding) | The operator mounts each partner's Secret at `<dir>/<domain>/`: the mount layout is the binding, no new key | M (2 days) | A partner whose token service lives under another domain needs the common parent domain as the folder; a subdomain taken over is inside the binding |
| (b) A map in the configuration: `config_as_code.secret_hosts: {<file>: [hosts]}`; a file without an entry is refused | Flexible (one token for unrelated hosts) | M (2 days) | One more list to keep in step with the mounts; a forgotten entry fails closed, which is right but is support load |
| (c) No references for project remotes: a value only, sealed in the database; files only through the operator's declarations (R-REPO-077) | Closes it entirely | M (1 day) | Partner tokens held in Git and rotated by Secret are gone for project remotes until configuration documents (R-OPS-029, P1) |
| (d) Keep: the mitigation stays operational ("mount only what the holders may use") | Nothing | 0 | Live wherever one directory holds several partners' tokens |

**Recommendation: (a).** It removes the constraint that made the gap (one directory, many partners, no binding). The operator who mounts a
file is the one who knows where it belongs, and the folder states it without a second list that can drift; the check sits where the
header is already built, so no recipient (origin, extra host, redirect) escapes it.

**Depends on:** nothing.

**Verified:** the reference rule, the resolver, the single place of the header. **Not verified:** whether a sensitive header value and
the outbound proxy's password also accept a reference (`Header.Value` is raw JSON, `internal/repository/remote.go:198-202`); the binding
must cover every secret field that does.

### D3 · Must a backup be encrypted before it leaves the cluster? (H-48, H-1314)

Theme 1. Gaps: H-48 (`docs/spec/backup-and-restore.md:3374`), H-1314 (`docs/security/stored-content-visibility.md:56`).

**The question.** Whoever can read the backup bucket reads the whole database: token hashes, personal data, the audit trail and the
permission model. Client-side encryption is specified (R-BAK-027, P1) and not built. Build it now, and should a backup without it be
refused?

**Today (verified).**

- The backup configuration has no encryption key (`internal/config/backup.go:14-31`) and `go.mod` holds no age library: R-BAK-027
  (`docs/spec/backup-and-restore.md:1971-1988`) is not built. Server-side encryption is transparent to every reader of the target.
- The pool names an encrypted connection's blob `pool/sha256/<h0h1>/<h2h3>/<digest>.<key id>`, so a reader confirms known files by name;
  Q-BAK-65 (b) (names by the copies' keyed names) is the owner's open question, recommended "together with R-BAK-027"
  (`docs/spec/backup-and-restore.md:3094-3122`).
- A plain connection's pool objects are package bytes, readable to the same readers; R-BAK-027 keeps them unencrypted on purpose
  (deduplication, server-side encryption).
- The backup pod holds no key ring and no key, by design (R-BAK-012, R-BAK-028); age needs only public recipients there.

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) R-BAK-027 as specified, optional: with `backup.encryption.recipients_file` set, table files and the blob list are age-encrypted; `restore` and `verify` take `--identity-file` | An operator who sets it closes H-48 | L (3–4 days) | Off by default, so most installations stay as today; H-1314 becomes the leak it describes |
| (b) (a), mandatory, with Q-BAK-65 (b): `backup create` refuses without recipients unless `backup.encryption.allow_plaintext: true` is set; an encrypted connection's pool object is named by its keyed name | One more item in escrow (the age identity, beside the key ring); the evaluation profile sets `allow_plaintext` | L (5–6 days) | A lost identity makes every backup encrypted to it unrestorable (the key ring's rule already); a plain connection's package bytes stay readable in the pool, the operator's choice of a plain connection |
| (c) (b) and every pool object encrypted, named by a keyed digest | Nothing in the target is readable without keys | L (8–10 days) | The backup pod must hold a naming key, against its "holds no key" design; restores need it too |
| (d) Keep P1, with the documented mitigation (a separate account, SSE-KMS naming only the backup and restore identities) | Nothing | 0 | Live in every installation that backs up |

**Recommendation: (b).** The backup is the largest exposure on the storage pages: one read permission on one bucket yields everything an
attacker would otherwise need the database for. A secure default with an explicit, named way out matches the enterprise rule; a warning
is not enough where the default is the risk. Doing Q-BAK-65 (b) in the same change writes the manifest's new form once, and it is what
Q-BAK-65's own recommendation says. (c) breaks the backup's keyless design for what is the operator's own choice of a plain connection.

**Depends on:** nothing. H-46 (signed manifests, #29), H-555 (scheduled verify, #79), H-1440 (#78) and H-1312 (#30) come later.

**Verified:** no encryption in the configuration or the module's dependencies, the pool names, Q-BAK-65's state. **Not verified:** the
exact line of the table-file writer (the effort is derived from the spec's scope: create, restore, verify, list, manifest, chart).

### D4 · Does hiding a version by a path pattern hold through remote and virtual repositories and through raw files? (H-655, H-656)

Theme 1. Gaps: H-655 (`docs/security/permissions.md:551`), H-656 (`docs/security/permissions.md:572`).

**The question.** A grant or a token scope can hide one version of a package by naming its file (Q-AUTHZ-255). On a local repository
that version disappears everywhere. Through a remote or a virtual repository the documents still list it with its manifest, README and
description, and through `/files/` its side files (npm's provenance bundle, NuGet's `.nuspec` and `.snupkg`) are still served. Should
version-level hiding hold everywhere, fail closed, or be limited to local repositories?

**Today (verified).**

- Q-AUTHZ-255 (a) promises that "every place that shows a package shows only the versions the caller may read"
  (`docs/spec/authorization.md:6519`), and `ReadScope.MayRead` decides a version on its document's and its file's path
  (`internal/formats/virtual.go:180-196`).
- npm's remote and virtual documents are keyed and validated by the endpoint's filter only (`formats.DocumentFingerprint`,
  `internal/formats/npm/handlers_remote.go:90`), not by the caller's hidden versions; NuGet's remote and virtual version lists and
  registrations likewise (the page's statement).
- `/files/` decides each path on its own (`internal/files/download.go:42-50`), so a side file of a hidden version passes when the pattern
  names the primary file alone.
- Dormant for name and folder patterns and for exposure rules; live for a version-level pattern read through a remote or a virtual
  repository, which is the URL most clients use.

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) Build the rest: the seam that decides a file `Classify` places in a version together with that version's file in `files.Service` (H-656); a version list per upstream document and per merge in the rendition cache, the hidden set's fingerprint in the keys of `serveFull` and NuGet's routes, and a merge that decides a version in the member whose entry it lists (H-655) | The promise of Q-AUTHZ-255 holds in every class | L (7–8 days; H-656's seam 2 of them) | Callers with a hidden set get renditions of their own: a lower cache hit rate for exactly those callers; the merge change touches npm's and NuGet's virtual code |
| (b) Fail closed: through a remote or a virtual repository, a package the caller reads only in part answers as missing; H-656's seam as in (a) | No leak; smaller | L (3–4 days) | Such a caller cannot install even the allowed versions through the virtual repository, its normal URL: a wrong answer to a client |
| (c) Declare it: version-level patterns hide files only on remote and virtual repositories, and the policy screen warns at the save | Honest | M (1 day) | The leak stays; the warning cannot know which repositories a selector will match later |
| (d) Reverse Q-AUTHZ-255 to package-level patterns only | The simplest model | M (2 days) | Its option (b) was rejected because "finer than a folder" cannot be told from the catalog; a feature the tests hold goes |

**Recommendation: (a)**, in two steps: H-656's seam first (it closes the side-file leak in every class), then H-655. A half-working hide
is worse than none, the virtual repository is the URL clients use, and (b) trades the leak for broken installs. If eight days are too many
now, (b) is the safe interim, never (c).

**Depends on:** nothing. H-347 (#13) and H-299/H-335 (#15) follow in this theme for the same callers.

**Verified:** Q-AUTHZ-255's promise, the decision interface, npm's rendition key, `/files/`'s per-path decision. **Not verified:** NuGet's
remote and virtual document code line by line (the page's statement is used); the effort split is derived from the page's list of what
closing needs.

### D5 · When a CI mapping, a policy or a group changes, what happens to the tokens already issued? (H-417, H-412, H-415)

Theme 1. Gaps on `docs/security/ci-federation.md`: H-417 (`:364`), H-412 (`:337`), H-415 (`:347`).

**The question.** A CI token carries its mapping's grants. Three of them follow later changes inconsistently: a group deleted and created
again under the same name gives its new rights to old tokens (H-417); a policy or group widened after the mapping's save escapes the write
rules the save enforced (H-412); a narrowed mapping does not take the wide grant back from tokens already out, for up to an hour (H-415).
One rule is needed: do issued tokens follow changes, and where are widenings checked?

**Today (verified).**

- The rights are the union of policy, group and inline grants per contribution (`internal/authz/ci.go:23`); groups are resolved **by
  name** through the index at use time (`internal/authz/ci.go:135-140`), policies at use time, inline grants rendered once at exchange and
  stored with the issuance (R-CI-013, `docs/spec/gitlab-ci-oidc.md:1389-1440`).
- The write rules (`pin_required`, `unprotected_write`, `unpinned_write`) run when a mapping is saved (`internal/ci/claims/check.go:291-305`)
  and when an issuer's pin settings change (`PinViolation`, `check.go:311-323`), not when a listed policy or group changes.
- A bulk revoke by mapping exists (`internal/ci/issuance.go:112`, R-CI-020); nothing calls it on a narrowing.
- R-AUTHZ-002 promises that a principal created later under a reused name inherits nothing; that holds for policies, bindings and owners,
  not for a mapping's group list.

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) Tokens follow live: groups stored by ID; an edit of a policy entry or a group that a mapping lists runs that mapping's write rules and is refused naming it; a narrowing re-renders the bundles of the mapping's live tokens from their frozen claims | Running jobs keep their token with the narrower grant | L (5 days) | Needs the issuance to keep the claims a re-render needs (not verified); the most code |
| (b) Frozen at issuance: policy and group grants resolved into the bundle at exchange; any change of the mapping or of a listed policy or group revokes the mapping's live tokens | One simple rule | L (3 days) | Every policy edit, also by someone unrelated to CI, ends running jobs' tokens mid-run |
| (c) Groups by ID; a narrowing of a mapping revokes its live tokens; an edit of a listed policy or group that would give a mapping writes its rules refuse is refused, naming the mapping | Each of the three closes where it arises | L (3–3.5 days) | A narrowing ends the running jobs of that mapping (they exchange again); a policy editor meets a refusal that names a CI mapping |
| (d) Keep; the manual names the bulk revoke | Nothing | 0 | H-417 is live for every system mapping that lists a group |

**Recommendation: (c).** A narrowing is a security act, and the administrator who narrows wants the old grant gone at once; revoking is
exactly that, and only that mapping's jobs pay. Groups by ID make R-AUTHZ-002's promise true for mappings too. Refusing a widening where it
is made keeps the write rules the safety net they are meant to be, without freezing every token. (a) differs only by keeping running jobs
alive on a narrowing, at the cost of an unverified re-render path.

**Depends on:** nothing. D6 touches the same `checkWriteRules`; building D5 and D6 in one package saves a pass. H-424/H-425 (#21) follow.

**Verified:** the formula, the by-name resolution, the save-only write rules, the existing bulk revoke. **Not verified:** whether the
issuance record keeps the claims needed for (a)'s re-render.

### D6 · May a read-only CI mapping on a company GitLab match projects by their path alone? (H-30)

Theme 1. Gap: H-30 (`docs/spec/gitlab-ci-oidc.md:4952`).

**The question.** On an internal GitLab where ordinary users create groups and projects, a read mapping that matches `project_path` or
`namespace_path` hands every package it can read to a project created later under a released path or a fitting name. Writes already need
an immutable ID (a "pin"). Should reads need one too?

**Today (verified).**

- On a private issuer the save refuses an unpinned mapping only when it writes through a policy, a group or an unbound inline grant
  (`internal/ci/claims/check.go:301-303`); a read-only mapping is saved with the warning `unpinned_condition` (`check.go:83`).
- The pin claims are `project_id`, `namespace_id`, `job_project_id`, `job_namespace_id` (`internal/config/ci.go:110`): a namespace ID pins
  one group level, not its subgroups.
- The opt-in pattern exists: `options.allowUnprotectedRefs` (`check.go:297`).

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) Reads need a pin too, no way out | Closed | S | "Every project below group acme may read" needs every subgroup's ID listed; breaks such mappings |
| (b) Reads need a pin unless the mapping sets `options.allowUnpinnedReads`, shown as a visible opt-in like `allowUnprotectedRefs` | The safe form is the default; the wide form is a deliberate, visible act | M (1 day) | An administrator who opts in carries the risk knowingly |
| (c) Keep the warning | Nothing | 0 | Live on every private issuer whose users may create groups |

**Recommendation: (b).** It follows the rule the code already applies to writes and the opt-in it already offers for unprotected refs:
safe by default, the wide case still possible and visible. (a) would make a common, legitimate setup impossible, because the pin claims do
not cover subgroups.

**Depends on:** best built with D5 (same function).

**Verified:** the write-only refusal, the pin claims, the opt-in precedent. **Not verified:** whether GitLab offers a claim that pins a
top-level group with its subgroups (if it does, (a) costs less than stated).

### D7 · After a restore, may the configuration bring back what the journal revoked? (H-565, H-2367)

Theme 1. Gaps: H-565 (`docs/security/ci-federation.md:433`), H-2367 (`docs/security/bastion.md:1569`).

**The question.** A restore replays the journal of revocations: a CI issuer disabled after the restore point (because its GitLab was
compromised) is disabled again. The next `quader migrate`, run with an older values file (disaster recovery from the values kept with the
backup, a GitOps revert), declares the issuer enabled and turns it back on (H-565). In the other direction, a declared Bastion token
rotated after the restore point is applied only at the next migration, so the old value works again until then (H-2367). Which wins after
a restore: the journal's revocation, or the configuration at hand?

**Today (verified).**

- `applyOne` writes a declared issuer over the stored row whenever the settings differ, which enables a disabled row
  (`internal/ci/issuers_declared.go:62-100`).
- **The precedent exists for role bindings:** a declared binding that a journal replay removed is not applied again; the migration logs it
  and an administrator confirms by binding it through the API (`internal/authz/declared.go:118-140`, Q-AUTHZ-235; the log line in
  `internal/app/migrate_declared.go:59-61`).
- Declared issuers are read-only in the API and the UI by the owner's decision of 2026-11-02 (Q-CI-16, `docs/spec/gitlab-ci-oidc.md:3707`).
- The restore Job applies no declaration (the page of H-2367); the migration that turns `restore.enabled` off does.

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) Keep: the configuration wins at the next migration | Nothing | 0 | Live when a restore is deployed with the values of the backup's time; the issuer of a compromised GitLab mints tokens again |
| (b) The revocation wins for every declared object, as for role bindings: a replayed disable, suspension or token revocation marks the object held; `quader migrate` leaves a held object as the replay left it and lists it; the operator confirms with one `quader admin` command (the API stays read-only, Q-CI-16). The restore's post-restore step applies the current declarations under the same rule, so a rotated declared token takes effect at once | One rule for every declared object after a restore; one confirming command | L (3–4 days) | An operator who restores and forgets to confirm keeps a legitimately re-enabled issuer off until they do: availability, visible in the migration's output |
| (c) (b)'s hold only, without applying declarations at the restore | Closes H-565 | M (2 days) | H-2367 stays until the upgrade that turns `restore.enabled` off |

**Recommendation: (b).** A revocation made because of a compromise must not come back through an older file, and the code already says
so for role bindings; extending the same rule to issuers and declared tokens removes the one inconsistency instead of adding a second
mechanism. Applying the declarations at the restore closes H-2367's window in the same change.

**Depends on:** nothing.

**Verified:** the overwrite, the role-binding precedent, Q-CI-16. **Not verified:** the code of the declared Bastion token's replay
(H-2367 is taken from its page).

### D8 · Who sees the raw error text an upstream sent? (H-1728)

Theme 1. Gap: H-1728 (`docs/security/remote-curation.md:248`).

**The question.** When a download from an upstream fails, Quader keeps the first 512 bytes of the upstream's error answer and shows them
on the remote's tab **Downloads** to every signed-in reader of the repository. A private registry's error page can name internal hosts,
accounts or tokens. Does every reader see it, or only the people who can act on it?

**Today (verified).**

- `failureView` returns the excerpt, the limit's headers and the address to every caller of the list
  (`internal/api/v1/remote_downloads_api.go:608-615`).
- In the same view the starter's name is already hidden from a reader who may not manage downloads (`remote_downloads_api.go:590-597`;
  `downloadManager` is `manage` on the repository, `:92-94`).
- A client's failed fetch writes such a row too (Q-CUR-19). The address is kept without its query (`internal/remotecuration/contracts.go:204-207`).
- The owner's rule of 2026-11-25: an error on a screen shows everything the answer carried.

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) Keep: every reader sees the excerpt | Nothing | 0 | Live for every remote whose upstream's error pages carry internal details |
| (b) The excerpt and the limit's headers only for holders of `manage` on the repository; other readers see the class, the code, the status and Quader's sentence | Those who retry and fix see everything; readers see why | M (1 day, with renders) | A reader who reports a failure has less to quote; the request ID and the time remain |
| (c) Redact for everyone: strip known secret shapes (an echoed `Authorization`, `token=`, credentials in URLs) before storing | Everyone sees a cleaned text | M (1–2 days) | Never complete: an internal host name or account is not a pattern |
| (d) (b) and (c) | Both | M (2 days) | As (c) for managers |

**Recommendation: (b).** It keeps the owner's rule for the people who act on the error (the answer they get carries everything) and gives
readers who cannot act Quader's own complete answer without the upstream's raw text; the view already draws the same line for the
starter's name. (c) promises a cleaning it cannot keep.

**Depends on:** nothing.

**Verified:** the view, the existing gate, the excerpt's place. **Not verified:** the web view's code (it renders what the API returns).

### D9 · Are the layers of an image Quader withholds still served by their digest? (H-607)

Theme 2. Gap: H-607 (`docs/security/oci-content.md:91`).

**The question.** After a restore, the journal replay withholds an image that had been deleted, for instance because it carried a malicious
layer: its manifest answers "not found". Its layers stay downloadable by digest for anyone who may read the image's name and knows the
digest. Should a withheld image's layers be refused too?

**Today (verified).**

- The serve check refuses a withheld manifest and its tag and lets every blob through: "the tombstone is a mark of manifests"
  (`internal/formats/oci/servecheck.go:10-19`; blob paths get no serve key, `servecheck.go:61-70`).
- `oci_references` records every manifest's blobs with an index on `(repo_id, name, target)` (`internal/meta/postgres/migrations/00055_oci.sql:29-41`),
  so "is this blob named by a manifest that is not withheld" is one indexed lookup.
- Tombstones are written only by a journal replay (`00055_oci.sql:43-56`): rare, and few names carry one.

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) For a name that carries a tombstone, a blob is served only while a manifest of that name that is not withheld names it. A replica keeps the set of names with a tombstone in memory, refreshed through the change log, so every other name pays nothing on the hottest route | The withheld image is gone as a whole until reinstated or deleted | M (2 days) | A layer that a withheld image and a kept image share stays served, correctly |
| (b) The same rule for every refusal of an image: withheld, the delivery rules (H-1724), the signature gate (H-1196), a vulnerability block | Uniform | L (5–7 days) | A decision over every referencing manifest's gates per blob read, on the hottest route; reverses Q-CUR-10 for blobs |
| (c) Keep | Nothing | 0 | Live after every replay that withholds |

**Recommendation: (a).** It closes the case the withholding exists for (a deleted image that may be malicious) with one indexed lookup paid
only by the rare names that carry a tombstone, so R-ARCH-027's hottest route keeps its cost. (b) reopens the delivery rules and the
signature gate, whose own entries (class C) answered them.

**Depends on:** nothing. OCI only: no other format shares content between versions by digest.

**Verified:** the serve check, the reference table and its index, who writes tombstones. **Not verified:** the change area a tombstone
write notifies today (the in-memory set needs one).

### D10 · Should a name one team claims stay hidden from other teams' security audits? (H-499)

Theme 2. Gap: H-499 (`docs/security/vulnerability-scanning.md:547`).

**The question.** When a team publishes a package under a name that also exists publicly, the name becomes "internal" for the whole
installation, and client audits (`npm audit`, the NuGet audit) stop reporting public malicious-package advisories for it. A consumer who
installs the public package of that name through a remote repository is then not warned: the dependency-confusion case. Should the claim
hide the name only from audits through the claiming repository?

**Today (verified).**

- `Audits.InternalNames` decides per format for the whole installation, with no repository (`internal/vuln/store/audits.go:152-165`).
- R-VULN-010 defines an internal name as one a claim of any local repository of the format covers (`docs/spec/vulnerability-scanning.md:686-703`);
  a first publish claims automatically (R-REPO-023).
- npm's audit counts withheld names in a notice; pnpm and Yarn show none (the page).

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) A name is internal for an audit only when a local repository reachable through the audited repository (itself, or a member of the virtual one) claims it; through a remote, or a virtual repository without the claiming member, the public advisories apply | A consumer of the public package is warned; the claiming team's own audits stay quiet | M (2 days) | Through a virtual repository holding both the claiming local member and a remote, the claim routes the name to the local member, so withholding stays right there |
| (b) Report claimed names too, as a separate "collides with a public malicious package" finding | Everyone is warned | M (1–2 days) | Every internal package that shares a public malicious name shows as malicious to its own team; pnpm and Yarn cannot tell it apart |
| (c) Keep the notice | Nothing | 0 | Live for npm and NuGet |

**Recommendation: (a).** A claim's purpose is routing in the virtual repositories that hold the claiming repository; outside them the name
means the public package, which is what a client fetches through a remote. Scoping the rule to the audit's path makes the withholding true
where it is true and nowhere else, without false alarms for the claiming team.

**Depends on:** nothing. npm and NuGet are the formats with client audits; a format that adds one inherits the rule.

**Verified:** the installation-wide rule and its definition. **Not verified:** the NuGet audit page's handler (npm's route knows its
repository).

### D11 · Should a version the upstream withdrew stay downloadable from the cache? (H-5, H-848; every format)

Theme 2. Gaps: H-5 (`docs/spec/repositories-and-proxy.md:10896`, NuGet), H-848 (`docs/spec/formats/ansible.md:4465`, Ansible).

**The question.** Public registries withdraw versions for security reasons. npm's remotes then refuse the cached files of a withdrawn
version by default. NuGet's and Ansible's remotes keep serving them to anyone who asks by exact path, so the cache preserves what the
upstream took down. Should every format follow npm's rule?

**Today (verified).**

- Only npm tracks removal (`TracksVersionRemoval` true, `internal/formats/npm/remote.go:47-49`; R-NPM-026: `npm.serveRemovedVersions: false`
  by default, tarballs answer 404 on every route).
- NuGet (`internal/formats/nuget/remote.go:60-63`), Ansible (`internal/formats/ansible/remote.go:39-41`), Debian
  (`internal/formats/deb/remote.go:41-42`) and OCI (`internal/formats/oci/remote.go:67-69`) do not; the engine then applies only the
  gone-package rule (`internal/proxy/engine.go:529`).
- Ansible already keeps a row per upstream version (`ansible_upstream_versions`, migration 00070) without a `listed` flag; npm's
  `npm_remote_versions` has it (migration 00016).

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) npm's rule for NuGet and Ansible: removal marks, a withdrawn version's files refused by default, a per-repository switch to keep serving (as `serveRemovedVersions`). Debian and OCI keep serving, as a protocol limit stated on their pages: an APT archive drops superseded versions every day and a registry moves tags routinely, so absence there is no withdrawal | A withdrawal reaches the cache in the formats where it means something | L (4–5 days: NuGet 2–3, Ansible 2) | A pinned build of a withdrawn version breaks (by design, as with npm); an upstream fault that empties a list must not mark versions (npm's rule already tells a refreshed document from an error) |
| (b) Do not refuse; mark withdrawn versions on the screens and in the cache view | Visible, nothing breaks | L (3 days) | The cache still hands out what the upstream withdrew |
| (c) Keep; an operator deletes by hand | Nothing | 0 | Live for NuGet and Ansible remotes |

**Recommendation: (a).** One rule, already chosen for npm, applied where the protocol can express a withdrawal; where it cannot (Debian,
OCI), the page says so instead of pretending. That is the every-format rule with its protocol limit named, and the limit for Debian and
OCI is the owner's to confirm.

**Depends on:** nothing.

**Verified:** which formats track removal, the generic rule, the existing tables. **Not verified:** that NuGet's flat container lists
unlisted versions (so that absence means deletion, not unlisting); the NuGet half's design rests on it.

### D12 · When a signer is blocked as stolen, what happens to artifacts someone released by hand? (H-1223, H-1239)

Theme 2. Gaps: H-1223 (`docs/security/artifact-signatures.md:425`), H-1239 (`docs/spec/signatures.md:6843`).

**The question.** In a repository whose signature gate is on, an administrator can release an artifact by hand. If its signer is later
blocked because the key was stolen, the release keeps passing the artifact, the block's impact count leaves it out, and there is no list
of releases across repositories to review. Should a block withdraw such releases, or show them for a decision?

**Today (verified).**

- A release passes its artifact whatever the signatures say (R-SIG-070, Q-SIG-88).
- The impact count subtracts every artifact a release still passes (`internal/signatures/gate/impact.go:137`, `174-178`): a block's dialog
  never shows them.
- Releases are listed per repository only (Q-SIG-227).

**Options.**

| Option | What changes | Effort | Risks, per case |
|---|---|---|---|
| (a) A block withdraws the releases of artifacts the blocked signer signed | Automatic | M (2 days) | An urgent release is withdrawn without its granter knowing |
| (b) The block's impact counts released artifacts separately, and its dialog lists them with "withdraw these releases" preselected; an installation-wide list of releases (H-1239) | The person who blocks decides, informed; reviewers have one list | L (3 days, with renders) | One more step in the block dialog |
| (c) Report only: the count shows them, nothing withdraws | Visible | M (1 day) | The stolen key's artifacts stay served until someone acts in each repository |
| (d) Keep | Nothing | 0 | Live for every gated repository with releases |

**Recommendation: (b).** The block exists for a stolen key, and an artifact released while its signer was unknown is the case it should
catch. Preselecting the withdrawal makes the safe outcome the default; the explicit choice keeps an informed exception possible, which (a)
takes away. H-1239's list is the place to review afterwards.

**Depends on:** nothing.

**Verified:** the release rule and the subtraction in the count. **Not verified:** the query that would find released artifacts by signer
(the gate's impact query finds candidates by anchor, key or identity, `internal/signatures/store/releases.go:75`).

## 3 · The rest, one line each, in order

Taken from each gap's current section and the research's reason; not re-read in code unless said. Size: S, M, L as above.

### Theme 1 · Access (continued)

| # | H-id | The question | Size |
|---|---|---|---|
| 13 | H-347 | Should a forwarded NuGet search tell a row-level reader the upstream's whole count, or only what the pages it saw support (changes R-NUGET-034's promise)? | M |
| 14 | H-283 | OCI's and Debian's virtual merges ignore `Restricted`: should OCI list only cached tags to a caller who may not fill, and Debian (an index built by a job for every caller) refuse such callers or build per caller? | M (OCI), L (Debian) |
| 15 | H-299, H-335 | A row-level reader's package list and NuGet search scan up to 200,000 versions (a size oracle, uncached load): compile the pattern set into SQL (Q-API-165), or bound it with a cache or a rate class? | L |
| 16 | H-1384 | At a Bastion a fresh credential tells a cached hidden path from a missing one by the number of requests: answer the first read with the conditional request and learn the shape in the background? | M |
| 17 | H-2118 | Should a Helm chart's README follow its package's download gates (malware, vulnerability block, delivery rules, signatures), not only the wiki's read? | S |
| 18 | H-71 | The chart's default is single-role, so the runtime login holds DDL rights: refuse single-role without an explicit value? | S |
| 19 | H-74 | The default object-store credential chain can reach the node's metadata service: drop the instance profile from `default`, make it a named source, warn which provider the chain resolved? | S |
| 20 | H-104 | A token revoked while its large upload runs still commits it: authenticate the credential again at commit (a seam `files.Service` and the format host lack)? | L |
| 21 | H-424, H-425 | The CI token owner model: disabling the owning project's mapping ends other projects' contributions, and a project mapping's end reaches tokens of other tiers in about 10.5 s, not 2 s (Q-CI-47)? | M |
| 22 | H-410 | `ca_bundle_ref` lets a holder of `ci:write` probe which files exist on a replica: confine it to a directory, or to declared issuers only? | S |
| 23 | H-52 | A break-glass rotation that no running replica notices opens no hold: a cluster-wide fingerprint of the current password and a rule for rollouts? | M |
| 24 | H-18 | Request and check `acr`/`amr` per identity provider, and what to do without them? | M |
| 25 | H-17 | A second factor for the break-glass account (TOTP or WebAuthn, enrolment, recovery)? | L |
| 26 | H-144 | Reading the audit trail leaves no event (except the export): an event per query, per session, or none? | S–M |
| 27 | H-987 | Clear the frequently visited names (`quader.frequent.<ID>`) at sign-out, ending them across sessions? | S |
| 28 | H-1941 | Show a rotation of a declared account's Secret in the audit trail (a credential fingerprint under the key ring, deduplicated across replicas)? | M |
| 29 | H-46 | Sign backup manifests with a key kept outside the target and the backup role (after D3)? | L |
| 30 | H-1312 | Pad encrypted blobs to size classes so the stored size no longer gives the exact plaintext size (storage cost)? | M |
| 31 | H-22 | A two-person rule for permission changes by `admin` and `security-admin`? | L (a feature) |
| 32 | H-21 | Reserve a name prefix for an owner, as NuGet's ID prefix reservation does? | L (a feature) |
| 33 | H-2 | Encrypt the upload spool with an in-memory key (CPU on every byte)? | L |
| 34 | H-1 | A sandbox for format parsers (a separate process, reduced credentials)? | L |

### Theme 2 · Integrity of what is served (continued)

| # | H-id | The question | Size |
|---|---|---|---|
| 35 | H-1107 | With the source `repository`, unsigned ClamAV `.cud` files are taken, so a holder of `deploy` on that repository can make everything clean: refuse them in the product and feed the tests' small database through the test profile (the dev-aids rule points the way)? | M |
| 36 | H-10 | Check shadowing at configuration changes too (a local repository added to a virtual one with remotes, a remote added or widened beside it), and how to refuse? | M |
| 37 | H-35 | Build R-NUGET-029 now (a catalog-leaf fetch per cache miss to compare the `.nupkg` with the upstream's digest; a measurement against nuget.org first)? | L |
| 38 | H-624 | `Valid-Until` and a periodic re-signing of unchanged suites for local Debian repositories (closes the freeze attack)? | M |
| 39 | H-727 | A virtual Debian member without `Valid-Until` can be frozen silently: show each member release's `Date` beside its age, or a maximum-age setting? | S–M |
| 40 | H-1039 | A remote image whose layers no client brought is never scanned: should the scanner start the background download, and who pays the fetch? | M |
| 41 | H-810 | Keep the Java database in a repository so image scans analyse JARs (an image of Java libraries reads "evaluated, no findings" today)? | L |
| 42 | H-2401 | Should raising the ClamAV pin add scan pressure (a new engine finds more with the same signatures), at the cost of a rescan load? | S |
| 43 | H-982 | A data source of runtime end-of-life dates, so packages for dead runtimes are graded like images on a dead OS? | L |
| 44 | H-495 | A summary event of the first import that counts the groups a `MAL-` record leads, or nothing? | S |
| 45 | H-490 | A notice for advisory reference links outside a configured list of hosts? | S–M |
| 46 | H-1216 | A retired identity's referrer stays among an image's referrers until re-signing: a removal-first work kind, and images without a receipt meanwhile? | M |
| 47 | H-1188 | An uploaded signing identity can be opened by every role holding the key ring and the database: a second ring or a seal only the worker holds? | L |
| 48 | H-1215 | Write Quader's attestation as a referrer into a remote's cache too (reverses Q-SIG-183)? | L |
| 49 | H-1189 | A timestamp authority or a log as an outside witness of an attestation's time? | L (infrastructure) |
| 50 | H-1192 | Signing keys in hardware (PKCS#11 or a cloud key store)? | L |
| 51 | H-79 | Sign the image and the chart, and pull by digest by default (signing left the release on 2026-10-29)? | M |
| 52 | H-578 | Stop automerging digest-only updates of the images that enter the release (`RUNTIME_BASE_IMAGE`, `SYFT_IMAGE`)? | S (the owner's policy) |
| 53 | H-589 | An empty token for the buildx download in `build.yml`, and pinning the cloudnative-pg publisher's key for `helm verify`? | S once chosen |

### Theme 3 · Availability under load and attack

| # | H-id | The question | Size |
|---|---|---|---|
| 54 | H-322, H-324 | One slow client takes every memory slot before authentication, and nothing caps connections: a per-address cap before step 6 and a listener cap, block or refuse, with generous defaults (NAT behind one address)? | M |
| 55 | H-211 | About 340 addresses fill the cluster's pending sign-in flows and stop browser sign-in for ten minutes: a stateless signed flow state, a per-address share of the cap, or a larger cap? | M |
| 56 | H-2449, H-389, H-456, H-2286, H-2356, H-2360, H-2320 | Should a Bastion with more than one replica require a Valkey of its own (a chart rule), instead of documenting per-replica counting, forgotten blocks and swept documents without one (against the smallest footprint)? | S |
| 57 | H-2270 | With the Bastion's own Valkey available, build Q-BAS-302 (b), a counter per area, so a shared bucket cannot pass `max_bytes` between listings? | M |
| 58 | H-2374 | A `HEAD` of a cold document makes the Bastion read up to 64 MiB: a lower `GET` bound for anonymous callers, or charge the `GET`'s bytes to the caller in `fillForHead`? | S–M |
| 59 | H-2288, H-2368 | A paced hit holds a replica's request slot for hours, and at the hour's turn a subject may hold twice its parallel transfers (`Charge.claimLease`): bound the paced holders, count leases across the turn? | S–M |
| 60 | H-2287 | Many addresses are many anonymous budgets at a Bastion, and hits are bounded only by `max_in_flight`: bound hits per prefix set, or leave it to the network in front? | M |
| 61 | H-2369 | A token's first request at a Bastion is charged only after the main installation's answer (rests on the owner's two budgets, Q-LIM-306): accept, or charge before? | S |
| 62 | H-2284 | A group rule tightened at a Bastion's place takes effect at the caller's next answer (5 min): a feed entry for rule changes? | S–M |
| 63 | H-1381 | A subject blocked after refusals, or at its request figures, keeps reading warm content through a Bastion, because the check consults no limit: let the check consult them (touches R-LIM-001, "hits are charged nowhere")? | M |
| 64 | H-582 | One remote repository can hold every fetch slot of a replica: cap a repository's share below the replica's limit and keep the limits and timeouts away from project Owners? LHF-5's cap hung the pre-emption tests, which need filler holds first. | M |
| 65 | H-583, H-353 | One populating caller can open a remote's circuit for everyone, and searches share it with downloads: count failures per distinct path or cache failing paths, and give queries a circuit and slots of their own (Q-ARCH-270)? | M |
| 66 | H-2354 | A Bastion's batch of up to 71 MiB is decoded whole at the main installation: a streaming decoder, or a smaller bound with the Bastion splitting its report (interface change)? | M |
| 67 | H-2301 | An anonymous version report costs up to 1,000 findings per holder, bounded per address only: a cache per version and epoch, or a rate class of its own? | M |
| 68 | H-14, H-156, H-506, H-590 | Build repository quotas (R-STOR-029, the `507`) and a per-principal bound on uploads and staged bytes in flight, across replicas? | L |
| 69 | H-609 | Bound the manifests parsed at once per replica (a semaphore sized from a measurement of the parse cost)? | S–M |
| 70 | H-563 | Charge an avatar decode's estimate (up to 96 MiB) to the memory guard at the door (changes `Ticket.Settle`)? | S–M |
| 71 | H-895, H-896 | A budget for Ansible documentation fetches (up to 6.5 MB per version, anonymous on a public remote) and a per-repository cap on queued fill jobs? | M |
| 72 | H-2137 | Debian contents reads can fill the queue `default`: a per-repository cap, or a queue of their own (a chart value)? | S–M |
| 73 | H-1725, H-1841 | A budget for a Maintainer's bulk downloads (one bulk can use up Docker Hub's anonymous window), and the person in the usage overview? | M |
| 74 | H-507 | A bound of names per mirror pass per format against a hostile upstream's feed, and how a pass ends at it? | S–M |
| 75 | H-449 | A range request costs a verified read of the whole cached object at a Bastion: read ranges with a cache key (reverses Q-BAS-82 for that mode)? | M |
| 76 | H-746 | Split the Debian mirror's index step across pages with a resumable cursor (minutes of memory, and a repeated step after a drain)? | L |
| 77 | H-751 | A lower default `connectTimeoutMs`, or no second attempt after a connect timeout, so a dropping upstream does not stall past Docker's header timeout? | S |

### Theme 4 · Data loss and wrong answers to clients

| # | H-id | The question | Size |
|---|---|---|---|
| 78 | H-1440 | An encrypted copy damaged at the provider enters the pool unauthenticated and stops the restore: copy the blob again when the scrub marks the pool's copy damaged (changes "copied once", R-BAK-032)? | M |
| 79 | H-555 | A scheduled keyless `quader backup verify --latest` as a chart CronJob with its own credential? | S–M |
| 80 | H-1254 | Deleted content outlives its deletion on a connection that was unreachable (up to eight days, for good when detached): a record of released copies, or a sweep at the circuit's close? | L |
| 81 | H-2459 | 167 indexed text columns keep the database's collation (an OS collation update can corrupt unique indexes): make them `COLLATE "C"`, and keep the package list's human order by sorting on `lower(name)` (the order change is the owner's)? | M |
| 82 | H-580, H-2031, H-1842 | Build the sweep of unused files (R-STOR-045) and a retention of untagged manifests, with the digest-pull safety window the owner sets (CI tags and synced moving tags grow the store; a discarded image's layers stay)? | L |
| 83 | H-1243 | An `apt update` through a Bastion can hit "Hash Sum mismatch" for upstreams without by-hash: revalidate the release documents on every request (Q-BAS-174 (b))? | S |
| 84 | H-348 | One remote member's unreadable registration page fails a virtual NuGet repository's whole merged registration with 502: a contract change that lets a merge mark one member partial? | M |
| 85 | H-752 | A Docker Hub mirror whose include names one spelling fills an image and then answers 404 to its pulls: let an include admit both spellings of a name it admits? | S |
| 86 | H-336 | NuGet remotes inspect cached packages under the default archive limits: hand the configured limits to the hook (a `RemoteContext` field, an ADR)? | S–M |
| 87 | H-444 | Download events spooled by a draining Bastion can be delivered twice: an event ID the main installation deduplicates on (interface change); the shared-bucket part goes with #56? | M |
| 88 | H-2161 | A NuGet version cached by a restore alone shows no upstream deprecation: read the registration at the fill, or a describe job as npm's? | M |
| 89 | H-2156 | The Ansible documentation search misses remote collections nobody opened: fetch the newest version's documentation at the version-list fill (one request and job more per collection, see #71)? | S |
| 90 | H-280 | A secret reference missing on one replica is found at its first use: a start-up sweep with a warning and a gauge (reverses R-REPO-033's line)? | S–M |
| 91 | H-738 | A Debian upstream signature failure that only a job meets is not counted or written as an event: count it where the job gets the fill's error? | M |
| 92 | H-2362 | On a shared bucket, a refill by another replica can stay unprotected for up to an hour: reopen Q-BAS-464 for option (b)? | S–M |
| 93 | H-2328, H-2407 | A Bastion shows a generic file's signatures as a badge only, and a list's grade without the check's time and database: one change of what the catalogue holds (interface)? | M |

### Theme 5 · Operator burden, cost and measurement

| # | H-id | The question | Size |
|---|---|---|---|
| 94 | H-1480 | The Bastions screen shows what the main installation can sign, not what a Bastion can read: carry the handover's outcomes per connection in the Bastion's report (interface)? | M |
| 95 | H-1242, H-1420 | Every pull with a registry token costs a token request and a check, and a credential-less `HEAD` is forwarded on every pull: keep the token probe's answer, and mark a credential-less `401` with the anonymous subject (interface)? | M |
| 96 | H-1395 | An official Docker Hub image through a remote without namespace prefix names two packages and carries none: one canonical package for both spellings (changes which grants match)? | M |
| 97 | H-464 | A client sending `Accept-Encoding: gzip` got no hit at a Bastion, cause unknown: an investigation first? | unknown |
| 98 | H-455 | Two Valkey round trips per request at a Bastion with Valkey: accept, or a local cache of non-blocks? | S–M |
| 99 | H-473 | Split `internal/cluster`, `internal/httpserver` and `internal/blob/s3` so the Bastion's binary carries none of the main installation's packages? | L |
| 100 | H-798 | A drained `api` or `packages` pod can run its whole grace period: an investigation (the next nightly's evicted-pod logs)? | unknown |
| 101 | H-821, H-803 | A reference environment to measure R-ARCH-027's targets and the sizing profiles? | L (infrastructure) |
| 102 | H-2276, H-2264 | Measure the busiest second of an `npm ci` and a large `dotnet restore` through a Bastion, and each format's upstream requests per act against a counting stub (measurements, not tests)? | M |
| 103 | H-2269, H-2343 | Join allowed reads into units (`authz.audit.reads: all`), and a retention run into one row per job? | S–M each |
| 104 | H-1390, H-441 | Run kit check 21 over the remote and merge fixtures, and add a kit check over `404`s for the marking? | M |
| 105 | H-714 | A layer two mirrored images share is fetched once per image name: link a blob the repository holds under another name before fetching? | M |
| 106 | H-829, H-980 | A maintained version count (H-1683) for the package list, and a stored grade with a server sort by grade? | M each |
| 107 | H-1910, H-2006 | Measure the dialog states in German too (about +20 s per CI run), and seed a CI issuance with a token row for its picture? | S each |
| 108 | H-2240 | An open window keeps the build it was loaded from: carry the server's build in a header and load the target address from the server on the next navigation (Q-UI-1370 rejected a notice and a timed reload)? | S–M |

### Theme 6 · Product polish

| # | H-id | The question | Size |
|---|---|---|---|
| 109 | H-1964 | A page's decorating read that failed alone comes back only with the page's Retry: re-read it with the page's live tick (the owner's no-reload rule)? | S |
| 110 | H-2081 | Show the documentation OCI, Debian and generic packages carry (a Helm chart's README, an image's description annotation, a Debian long description and doc files): which count as regularly present? | M per kind |
| 111 | H-2223 | Used by: mark the dependents whose range holds the version on the page (range grammars per format)? | M |
| 112 | H-2134 | Link a Debian relation only to a package of the version's repository or its virtual one? | S–M |
| 113 | H-2151 | List the principals who may publish under a name (needs the effective-permissions read, R-AUTHZ-024)? | L |
| 114 | H-2173 | The version cell with a mark and a signature badge puts the table of versions into blocks at 1,024 px: find the item that holds its least width and let it wrap? | S |
| 115 | – | The search results' package tab stacks at 1,440 px (found on 2026-11-29 at 09:1x, before the vulnerability column too): which column gives way? | S |
| 116 | H-2191 | ClamAV's endpoint addresses as fields on the admin page, or freshclam's command in the panel every client command uses? | S |
| 117 | H-2180 | Give a detached signature on the screen (the publish dialog, the version page, or both) for a gated Ansible repository? | M |
| 118 | H-2183 | The SPDX licence check, the sanity ignore files and the execution-environment files in the Ansible import (embed and keep the SPDX list)? | M |
| 119 | H-860 | Let the upstream test read the body and give Galaxy's `/api/` hint (a contract addition; NuGet gains it too)? | S–M |
| 120 | H-891 | Where `ansible.builtin` and foreign fragments come from (bundled, with licence questions, or looked up across repositories)? | M |
| 121 | H-892 | Warn on a `DOCUMENTATION` that is no literal (reverses R-ANS-034's "no docs, no warning")? | S |
| 122 | H-2101 | Link references to other collections: to the public documentation site for `ansible.builtin`, or only to collections this installation holds? | S |
| 123 | H-2142 | Translate a changelog's headings: store it structured and title it in the screen, or render per language on the server? | S–M |
| 124 | H-2143 | A changelog flag in `metadata.docs`, so a version in state `none` shows its changelog? | S |
| 125 | H-2120, H-2141 | A remote role's minimum Ansible version, platforms and licence, and its entry points, read from the cached archive? | M each |
| 126 | H-2170 | List a Debian package's maintainer scripts in Package details? | M |
| 127 | H-2200 | Keep a Debian upstream package's long description, homepage and relations in the catalogue (a migration, and `Translation-en`)? | M |
| 128 | H-2192 | Escape brackets in PowerShell's `-OutFile` (try 5.1 and 7 on Windows first)? | S |
| 129 | H-766 | Give a holder of `manage` without `repositories:read-config` the key and index panels outside the settings page? | S |
| 130 | H-1238 | Name each platform's decision under a refused image index? | M |
| 131 | R-UI-098 (2026-11-30, findings package) | The search results' package list at 1,440 px with the side bar pinned stacks its rows: eight columns at their least widths need 1,270 px against 1,128 px of room. Merge Project and Repository into one "Where" column so it stands as a table there, or keep the columns and the stacking? | S |
