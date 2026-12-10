# FULL.md block C (M6–M12) against origin/main · 2026-12-06

> **State (2026-12-10):** a snapshot of 2026-12-06, kept as the reference for the global features the owner set aside "not to be
> forgotten" (the former `promt.md`, the entry "Block C of FULL.md audited against main"). Built since, so their rows are history:
> the ranked ten (file search, restore onto existing blob stores, the permission explainer, the Valkey endpoint mode, properties and
> property sets, delegated policy management, checksum files, SCIM, the device-grant login), the eight of the same day (#68, #79,
> #32, #113, #25, #43, #111, #99 A and B), time-limited dismissals, npm login through the browser, NuGet autocomplete and symbols,
> R-CI-023 with its screens, R-CI-024's grant kinds, NuGet's re-parse of every stored package (R-NUGET-025); the unused repository caps (R-STOR-044) were removed. **Still open:** webhooks, configuration as code,
> build metadata, notifications and the e-mail invitation, the trash can, copy and move, curation policies and further risk facts,
> a separate content origin, GitLab subgroup IDs, the format-specific rest of M6 and the section "Open
> global product features block C does not list". Each is re-checked on `main` before it is planned. Paths under `.dev/` name
> working files that are not in the repository.

Base: `origin/main` = `2f2bf9f7c` (the main checkout is on it, clean). Method: every bullet read against the routes, the config,
the migrations and the spec IDs in code; the evidence record (`origin/coverage:docs/coverage/implemented.txt`, written from
`2c05f81d5` on 2026-12-05, i.e. **before** #82 landed) used as a hint only, never as proof. Sizes: S < ½ day, M ~1 day,
L ~2 days, XL more. "Fits" = one builder package that can land by Wednesday evening 2026-12-09.

The eight packages in work (owner, 2026-12-06, "Ja bitte plane jetzt die umsetzung der 8 Punkte"): #68 quotas, #79 scheduled
backup verify, #32 name-prefix reservation, #113 who may publish (builds R-AUTHZ-024's effective read, `.dev/w32-113-plan.md:23-25`),
#25 break-glass second factor, #43 runtime EOL, #111 Used-by ranges, #99 Bastion binary.

## M6 · npm and NuGet completion (all format-specific)

| Bullet | Status | Evidence | Open part · size · overlap | Owner |
|---|---|---|---|---|
| npm login (web, legacy), search, deprecate, single-version docs | **partly** | deprecate built: `internal/formats/npm/handlers_deprecate.go:1-6`, wired `publish.go:103` (R-NPM-018); single-version doc `routes.go:62` (R-NPM-014). Login and search are deferred paths answering 404/501: `routes.go:118-128` (`-/v1/login`, `-/v1/search`, `-/user/…`); `00016_npm.sql:8` defers `search_vector` | R-NPM-020/021 + R-AUTH-034/035 login: L (shared `cli_login` approval page). R-NPM-037 search: M (Q-CUR-28 keeps the upstream search in the catalogue, local search stays P1) | none |
| audit forwarding opt-in, external dep rewrite, metadata recalc, upload without client | **partly** | audit built incl. forward mode: `handlers_audit.go:25-30`, `settings.schema.json:41-60` (`local`/`forward`/`disabled`). Rewrite R-NPM-034: no code. Recalc R-NPM-035: reindex endpoint only serves Debian (`internal/api/v1/reindex.go:15-17`). Raw deploy R-NPM-036: refused (`hooks.go:65`) | R-NPM-034 M, R-NPM-035 M, R-NPM-036 M | none |
| Further upstream registries with own credentials | **built** | R-NPM-023 generic `remote.*` credentials (`remote.go:19`, `probe_hint.go:12`), evidence row | — | — |
| NuGet autocomplete, symbol server, symbol proxy | **not built** (push only) | `handlers_stub.go:24-30`: autocomplete and `/v3/symbols` answer not-implemented; the `nuget-symbol-index` job only records the package (`formatdata/nuget/symbols.go:26,73`) | R-NUGET-011 S–M; R-NUGET-021 M–L; R-NUGET-022 L | none |
| NuGet vuln pass-through + in registrations, embedded icon/licence/README, reindex | **partly** | embedded files built (R-NUGET-024: `paths.go:58`, `index.go:49-70`, route `routes.go:92-96`); registrations pass the upstream's `vulnerabilities` through (`registration/registration.go:110-113`); upstream VulnerabilityInfo mode refused (`vuln_documents.go:44-53`, R-NUGET-023); own vulns in registrations R-VULN-032 not built; reindex R-NUGET-025 not built | R-NUGET-023 S–M, R-VULN-032 S–M, R-NUGET-025 M | none |
| pnpm 11/12 unpublish through a virtual (Q-NPM-49 p.5) | **not built** (by design) | `docs/spec/formats/npm.md` Q-NPM-49 l.52-56: "examined again in M6" | decision, not code: S once decided | open question, his (Q-NPM-49 "Open, for the owner") |
| Tests extended | follows the above | — | — | — |

## M7 · Storage lifecycle and retention (global)

| Bullet | Status | Evidence | Open part · size · overlap | Owner |
|---|---|---|---|---|
| Cleanup and retention policies with dry run | **built** (caps on push open) | `internal/cleanup/*`, migration `00204_cleanup_rules.sql`, API `/cleanup-rules…/preview`, `…/execute`, `…/marks`, `/cleanup-runs/{id}/report` (openapi); conditions `cleanup/model.go:98-108` incl. `keepNewest`; untagged OCI retention `00206`; commits 99738c251, b8034b5af, 2f2bf9f7c. Not built: R-STOR-044 caps on push / R-REPO-007, R-STOR-043 build cleanup | R-STOR-044 M (partly covered by `keepNewest`; Maven snapshots, OCI tags). R-STOR-043 needs builds (M9) | #82, "Speicher aufräumen beziehe ich auf alle Formate …" (promt.md ~l.1923) — built |
| Storage accounting and quotas | **partly** | summary R-STOR-028/R-OPS-023 built (`internal/blob/summary/summary.go:1,35`, `00109_storage_summary.sql`); project storage R-STOR-049 built; `quota` member and R-STOR-029 not | quotas = **#68, in work** | "Dann bitte #68" (2026-12-06) |
| Cleanup of unused cached remote content; trash can | **partly** | R-STOR-045 built: `internal/app/wire_remote_cache.go:12` (daily 03:00), `unusedRetentionHours`, commit 0d79f9d42, 7efd0fdef. Trash R-STOR-022/023 not: `internal/items/delete.go:97`, `formats/oci/hooks_remove.go:112`; restore hooks already exist (`formats/deb/hooks.go:362`, npm/nuget `hooks_remove.go`) | trash + R-UI-014/R-UI-034: **L–XL** (every format's delete path, settings doc with ETag, UI, GC interplay, H-2579) | O2 "b" (remote cleanup) built; trash: none |

## M8 · Content operations and search (global)

| Bullet | Status | Evidence | Open part · size · overlap | Owner |
|---|---|---|---|---|
| Copy, move and properties on files and packages | **not built** (only repository move between projects) | no code for R-STOR-019/020/021/009, R-API-026/027, R-UI-013; `/repositories/{repoKey}/move` is R-REPO-060 | copy/move **L–XL** (derived rows per format: npm docs, NuGet registrations, OCI manifests, Debian indexes); properties + sets + deploy-time **M–L** | none |
| Checksum files, folder listings, chunked upload sessions | **partly** | listings R-STOR-017 built (`internal/httpserver/content.go:10`); upload sessions R-STOR-011 built (`app/wire_blob.go:136`, migrations 00054/57/58); deploy-by-checksum as format `Link` (`formats/host.go:116`, `formathost/ingest.go:92`) but not on `/files` (R-API-026); sidecars R-STOR-010 not built | R-STOR-010 **M** (trust-server half S); its client is Maven | none |
| Search API and search in the UI | **partly** | header search built (R-UI-095, R-API-060 `/search/suggestions`, `/search/documentation`, `docs_search_api.go:29`); file search R-API-028 `/search/items` and R-UI-015 not (no route in `api/openapi.yaml`); SRCH spec page not written | R-API-028 + R-UI-015 **L** (trigram index migration, read filter, form); property filter needs properties | none |

## M9 · Automation and integration (global)

| Bullet | Status | Evidence | Open part · size · overlap | Owner |
|---|---|---|---|---|
| Webhooks: signed, retries, delivery log | **not built** | R-OPS-035…044, R-API-041, R-UI-039 (status line of operations-and-observability.md); only the role `webhook-admin` exists (`internal/authz/roles.go:15`) | **XL** (outbox, envelope, subscriptions, signing, templates, retries with outbound protection, log, UI) | none |
| Configuration as code | **partly** (values only) | doc mechanism not built: `internal/config/config_as_code.go:3-8`; values already declare CI issuers, role bindings, upstream accounts, Bastions, OCI retention (409 `managed_by_config`) | R-OPS-029…032 **XL** (repositories, policies, mappings, diff/apply, export, bootstrap) | D7 "values file rules them all" governs it |
| Build metadata | **not built**, spec page missing | R-AUTHZ-027 points to an unwritten `builds.md` (`authorization.md:2809-2811`); roadmap Q-AUTHZ-8 | **XL** + spec | none |
| Notifications | **not built**, no spec page | token expiry is a banner + event only (R-AUTH-032); mail R-OPS-033 not built, no `mail` key in `internal/config/config.go:14-84` | SMTP alone M, plus notification design; needs an SMTP relay | e-mail of expiring tokens sits in E (P2) |
| E-mail invitation | **not built** | Q-UI-585 field text | needs SMTP | **"Option c, aber erst später"** (W-12, 2026-11-20); promt.md l.14302 "Decided, not built now: W-12, an invitation by e-mail, later" → **stays later** |

## M10 · Identity, access and CI breadth (global, one npm bullet)

| Bullet | Status | Evidence | Open part · size · overlap | Owner |
|---|---|---|---|---|
| SCIM; auto-join; dormant deactivation | **partly** | auto-join R-AUTH-019 `internal/auth/principal/groups.go:240,267`; dormancy R-AUTH-021 task `user-dormancy` `internal/app/wire_identity.go:407`, `manager.go:731`; SCIM R-AUTH-039 not (no `/scim` route) | SCIM **L**; no SCIM client at hand to test against except a double | none (SCIM note muted on a screen, promt.md l.4281) |
| Security, repository, webhook administrator roles | **built** | `internal/authz/roles.go:12-24`, R-AUTHZ-011/012 evidence rows | — (webhook-admin has no webhooks to manage) | — |
| Delegated policy and CI-mapping management | **partly** | projects + owner-managed CI mappings built (phase 5a, Q-CI-26); R-AUTHZ-025 not; R-CI-023 delegations not (`internal/ci/types.go:31`); R-AUTHZ-024 effective read comes with **#113**, the explainer (`/authz/explain`) stays open | R-AUTHZ-025 M; R-CI-023 L; explainer M after #113 | Q-AUTHZ-7 keeps delegations apart from projects |
| Token rotation, last-used; browser handoff for other CLIs | **partly** | rotation `internal/auth/token/rotate.go:16`, `/tokens/{id}/rotate`; last-used `internal/auth/stage.go:45`; device grant R-AUTH-036 not (no `/auth/device/*`) | R-AUTH-036 M–L (shares the approval page with npm web login R-AUTH-034); no tool uses it today | none |
| GitHub Actions, generic OIDC issuers, CI snippets | **built** | provider profiles `internal/ci/profile/table.go`, fixtures github/circleci; snippets `internal/ci/mappings_snippet_providers.go:1-3`; R-CI-025/031/033/034, R-CI-027 evidence. R-CI-024 extra grant kinds not | R-CI-024 M (not a FULL bullet) | — |
| npm trusted publishing and provenance | **partly** | provenance bundle stored and served (R-SIG-028, `routes.go:103`); exchange R-NPM-022 not (`internal/config/npm.go:9`, `-/npm/v1/oidc/token/exchange` deferred `routes.go:126`) | R-NPM-022 **L** (format-specific on the global exchange) | none |
| GitLab subgroup IDs | **not built** | — | — | **parked by the owner 2026-11-02, "to be discussed, not decided"** (FULL.md l.200-206) → stays |

## M11 · HA and deployment breadth (global)

| Bullet | Status | Evidence | Open part · size · overlap | Owner |
|---|---|---|---|---|
| Worker pools | **built** | `docs/spec/ha-and-helm.md:272` "Built (phase 6a)"; `deploy/helm/quader/templates/_units.tpl:9` (`worker-vuln`) | — | — |
| Valkey primary-endpoint mode | **not built** | `internal/config/valkey.go:11` `oneof=sentinel|standalone`; `ha-and-helm.md:2690` "`valkey.mode: endpoint`, P1 (Deferred)", Q-HA-14 | **M**; DNS-following failover can only be shown with a stand-in, not a managed service | none |
| Separate origin for package content | **not built** (key only) | `internal/config/server.go:28` `content_base_url`, used only in validation (`config/endpoints.go:581`) and `downloadlinks/hosts.go:33`; R-ARCH-029 + R-HA-055 | **L**; roadmap calls it deployment hardening; needs a second host + cert | none |
| Restore onto an existing blob store | **not built** | `docs/spec/backup-and-restore.md:3`; no `--existing-blobs` in code | R-BAK-025 **M**; **same package as #79** (`internal/backup`) → sequence after #79 | none |
| Container install without Kubernetes | **built** | `deploy/compose/` (compose.yaml, README), commit e5d770fa6 (2026-12-04) | — | owner's ask 2026-12-04 ("einfaches docker-compose Manifest") |

## M12 · Upstream curation (global)

| Bullet | Status | Evidence | Open part · size · overlap | Owner |
|---|---|---|---|---|
| Curation policies: vulnerable/too-new, dry run, waivers, compliant fallback | **partly** (manual curation only) | delivery rules allow/block, ranges, sync, examination, catalogue built (`docs/spec/remote-curation.md:3-15`, `internal/remotecuration/*`); triage blocks + malicious block built; policy conditions deferred (`remote-curation.md:2170-2171`) | **XL**, spec page to write | Q-VULN-20 (a), decided 2026-10-31: triage only, a threshold "may come later with upstream curation (M12)"; minimum release age is parked in FULL.md G |
| Further risk facts (licences, EOL, project health); curation audit | **partly** | EOL for non-image packages = **#43, in work**; licences are F "Later" (licence scanning); project health: no source | rest **XL** | licences: Later |

## Ranked: open, global, fits by Wednesday

1. **File search** R-API-028 + R-UI-015 (M8) — **L**. The one user-facing gap left in "search"; no dependency (the property filter waits for properties). No overlap with the eight.
2. **Restore onto an existing blob store** R-BAK-025 (M11) — **M**. Give it to #79's builder after #79 (same `internal/backup`), or start it after #79 lands.
3. **Effective-permission explainer** `POST /authz/explain`, the rest of R-AUTHZ-024 (M10) — **M**, strictly after #113, which builds the effective read.
4. **Valkey endpoint mode** (M11) — **M**. The managed-provider failover remains "not verified".
5. **Item properties + property sets + deploy-time properties** R-STOR-020/021/009, R-API-026 (M8) — **M–L**. Expert feature, details on demand.
6. **Delegated policy management** R-AUTHZ-025 (M10) — **M**. Low value while access is members + visibility.
7. **Repository caps on push** R-STOR-044 / R-REPO-007 (M7) — **M**. Mostly covered by `keepNewest`; its real client is Maven snapshots.
8. **Checksum sidecars** R-STOR-010 (M8) — **M**. Global mechanism, but Maven is its only real client, so it fits better with Maven after Thursday.
9. **SCIM** R-AUTH-039 (M10) — **L**, a marginal fit. Enterprise value; no SCIM-capable IdP in the owner's stack (Dex).
10. **Device-grant handoff** R-AUTH-036 (M10) — **M–L**. No tool consumes it yet.

## Open, global, does not fit by Wednesday

- Webhooks (M9): **XL**.
- Configuration as code (M9): **XL**.
- Build metadata (M9): **XL**, and `builds.md` is not written yet.
- Notifications (M9): no spec page. Needs SMTP (R-OPS-033, M) and a relay.
- E-mail invitation (M9): **owner "erst später"**, so it stays later.
- Trash can (M7): **L–XL**.
- Copy and move (M8): **L–XL**.
- Curation policies (M12): **XL**, spec page to write. Q-VULN-20 means a threshold only "later with M12".
- Further risk facts / curation audit (M12): **XL**. EOL is #43; licences are Later.
- Separate content origin (M11): **L**. It is hardening, so it belongs with the nine hardenings the owner kept parked.
- R-CI-023 delegations (M10): **L**, low value.
- GitLab subgroups (M10): the owner parked it, still to be discussed.

## Open global product features block C does not list (spec status lines, verified in code)

- Nested virtual repositories R-REPO-018: **L**. Refused at `internal/repository/members.go:195`.
- Pass-through mode R-REPO-044: **M–L**. Refused at `validate_remote.go:404`.
- Client certificates for upstreams R-REPO-034 and custom upstream headers R-REPO-036: **M each**. Refused at `validate_remote.go:170,173`. Named proxies R-REPO-037 are partly built (`upstream.go:50`).
- Batch operations R-REPO-014 / R-API-023 and quick setup of a repository set R-REPO-015 / R-UI-023: **M each**.
- Time-limited dismissals R-VULN-031: **S**, no code. The cheapest open global item.
- Installation-wide cache flush R-OPS-047: **S–M**, an operator feature. Support bundle R-OPS-027: **M**.

## Found on the way

- **Spec status lines are stale in places.**
  - `storage.md` (l.3-7) lists R-STOR-045 as not built, and `repositories-and-proxy.md` lists R-REPO-046 as not built. Both have been built since 0d79f9d42.
  - `api-and-ui.md` lists R-API-043 "retention policies" as not built. Its paths (`/api/v1/retention/policies…`) were superseded by the built `/cleanup-rules`, so R-API-043's text no longer describes the API.
  - `api-and-ui.md` and `identity-and-authentication.md` list R-UI-279…281 and R-AUTH-047 as not built. The code (CI view, provider connections) and the evidence record both show them built.
- **The evidence record is one landing behind.** It predates #82, so R-STOR-037…045 are missing from it. It still has rows for refusal-only requirements: R-REPO-036 and R-REPO-037 count as "implemented", but they only hold the `notApplicable` refusal.
- **NuGet symbol packages are accepted and stored but never served.** The push works, the index job is a no-op, and `/v3/symbols` returns not-implemented.
- **FULL.md is out of date for M10 and M11.** Block C reads all ⚪, but these M10/M11 bullets are fully built: admin roles, CI issuers and snippets, worker pools, compose. M7's cleanup, M7's remote-cache expiry and M10's rotation, last-used, auto-join and dormancy are built too. FULL.md stays frozen, as the owner wants (promt.md l.211).
