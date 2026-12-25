# Security review · module 15: CI federation, the assistant, documentation search

Part of the [security review report](../SECURITY_REPORT.md): what 2 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/ci` with every subpackage, `internal/auth/{ci_principals,issuer}.go`, `internal/api/v1/ci_*.go`;
`internal/{agent,docssearch,manual}`, `cmd/{quader-docs-search,quader-docs}`, of `internal/api/v1`: `agent_api.go`,
`agent_usage_api.go`, `docs_search_api.go`, `guide_api.go`; `docs/security/{ci-federation,agent}.md`.
Focus, CI: token validation at the exchange (issuer exact match, audience, times, algorithm allow-list, discovery and JWKS fetch
through the egress policy, `jwks_uri` on another host), replay, claim mapping (anchoring, wildcards across `/`, case, fork pull
requests, mutable names against immutable ids, user-controlled claims), who creates issuers, mappings and delegations and with
what ceiling, auto-provisioning from claims, lifetime and scope of the issued credential, rate limit of the unauthenticated
exchange. Focus, assistant: whose authority a tool call carries, prompt injection through content the assistant reads leading to
tool calls or exfiltration, confirmation of writes, what is sent to the model endpoint, who sets the endpoint and its key,
conversations of another user, usage limits, an MCP endpoint and its authentication; the documentation search (query handling,
paths in `serve`, where the embedding model's files come from and their integrity), templates in `internal/manual/site.go`.

## Findings

1 Medium · 4 Low · 4 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-039](#sr-039) | Medium | Confirmed | The journal replay does not compare what a provisioning choice administers |
| [SR-173](#sr-173) | Low | Confirmed | A repositories template counts the slash between project and key as its anchor |
| [SR-174](#sr-174) | Low | Confirmed | One address can hold the docs search's request slots with slow request bodies |
| [SR-175](#sr-175) | Low | Confirmed | The CI snippet writes a pinned branch, an environment and the audience into YAML without quoting |
| [SR-176](#sr-176) | Low | Confirmed | An answer of the model endpoint or of the docs search is held in memory without a size bound |
| [SR-294](#sr-294) | Info | Suspicion | The form-value redaction loops without end when a secret's pointer cannot be removed |
| [SR-295](#sr-295) | Info | Suspicion | A pin leaf with ignoreCase counts as a pin and as inside a delegation's IDs |
| [SR-296](#sr-296) | Info | Confirmed | The single-use record of a subject token ends with a raised clock skew or the issuer's recreation |
| [SR-297](#sr-297) | Info | Confirmed | A stored assistant key follows the endpoint to another port of the same host |

<a id="sr-039"></a>

### SR-039: The journal replay does not compare what a provisioning choice administers

- **Severity / CWE:** Medium / CWE-281
- **Status:** Confirmed (comparator, update rule, the write of the replay and the record of the journal entry read;
  the rule compared with R-CI-020 of `docs/spec/ci-federation.md:2365-2393`; no replay run)
- **Fixed:** 2026-12-23, by the change "after a restore, a pipeline that provisions Quader administers no more than it was last
  narrowed to" (package SRF-CI-1; R-CI-020, Q-CI-150, Q-CI-151). It held in both directions, at the unit tier and against
  PostgreSQL: a choice narrowed from everything to a list was reported `already in effect` and left wide, and a list widened to
  everything beside a removed policy was `applied`. `optionsNarrow` judges what a choice administers as sets of texts
  (`provisioningNarrows`, `internal/ci/journal_replay.go`): a narrowing is applied, an entry that only widens is skipped, and
  what cannot be ordered, `team-*` to `team-a` included, suspends the mapping. A test changes every member of both journaled
  records and fails for one that is neither compared nor on the explicit list of ignored members. Found by the builder beside
  the finding: an after-state without ordinary grants never counted as narrowing, so every update entry of a provisioning choice
  that has none (R-CI-040) suspended it at a restore; Q-CI-151 lets it follow the rules of every other choice. Not this
  finding's, measured by the builder: a second full replay suspends an object that was narrowed twice (R-HA-054's shared update
  rule; it fails closed); the plan's follow-up SRF-REPLAY-1 takes it.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/ci/journal_replay.go:587-590` (`optionsNarrow`), `:571-585` (`mappingNarrower.Narrows`),
  `:382-385` and `:398-410` (`updateMapping`), `:418-423` (`writeMapping` writes `optionsJSON(after.Options)`);
  `internal/ci/claims/grants.go:322-329` (`Options.Provisioning`); `internal/journal/replay.go:193-202`
  (`ApplyUpdate`); `internal/ci/mappings_write.go:482-490` (`widens`, which knows the gap for the live write)
- **Description:** A provisioning choice stores what it administers in the mapping's `options.provisioning`
  (`{"projects": "all"}` or a list of project keys and patterns). The record of `ci.mapping.updated` carries it, and
  `readStrict` accepts it, because `claims.Options` knows the member. The comparator of R-CI-020 then judges the
  options with `optionsNarrow`, which looks at `AllowUnprotectedRefs` alone. R-CI-020 says "any other difference,
  including a field the comparator does not know, makes it false"; its table has no row for `options.provisioning`.
  So two records that differ only in what the choice administers are equal to the comparator in both directions.
  The live write path knows this: `widens` answers false for every choice before it asks the comparator. The
  replay has no such case. Two results follow:
  1. An entry that only narrows the choice (all projects to one project) meets
     `Narrows(current, after) && Narrows(after, current)` and is reported `already in effect`. Nothing is written.
     The restored choice administers everything again, and the replay's report says the narrowing holds.
  2. An entry that removes a policy or lowers the lifetime bound and, in the same PUT, widens the choice (one project
     to all) passes `Narrows(current, after)`. `ApplyUpdate` applies it, and `writeMapping` stores the wider
     `options.provisioning` over the restored one. R-HA-054 says access granted after the point in time is not
     restored. A later entry that narrows it back falls under result 1.
- **Trigger condition:** An operator restores a backup or a point in time and the journal replay runs (R-HA-054).
  After the restore point, a holder of `ci:write` and `roles:write` had replaced a provisioning choice of the tier
  `provisioning` with a narrower `provisioning` member (result 1), or with a wider one beside a narrowed grant
  (result 2). No one has to act with bad intent at the replay. Who gains is whoever can run a job that matches the
  choice's condition (who may push the pinned branch, H-2982). A project's choice (R-CI-041) always administers its
  own project and is not affected.
- **Impact:** A provisioning token of a choice for all configuration holds `projects:*`, `policies:*`, `ci:*`,
  `identities:*`, `settings:*` and more on every operation that declares `x-quader-ci: provisioning`
  (`docs/security/ci-federation.md:381-382`). After the restore a pipeline that an administrator had bound to named
  projects administers the installation again. The replay summary does not show it (`already in effect`, or
  `applied`), so the operator has no reason to look.
- **Fix recommendation:** Make the comparator read the member, and fail closed where it cannot order two values.
  Add the row to the table of R-CI-020 in the same change.
  ```go
  // optionsNarrow: allow_unprotected_refs may become false; what a choice administers may only shrink.
  func optionsNarrow(c, a claims.Options) bool {
      if !c.AllowUnprotectedRefs && a.AllowUnprotectedRefs {
          return false
      }
      cp, ap := c.Provisioning, a.Provisioning
      switch {
      case cp == nil || ap == nil:
          return cp == nil && ap == nil
      case ap.All:
          return cp.All
      case cp.All:
          return len(ap.Projects) > 0
      }
      return narrowedSet(cp.Projects, ap.Projects)
  }
  ```
  With this, `widens` needs no special case for a choice to be correct, but keeping it costs nothing.
- **Regression test:** `internal/ci`, beside the comparator cases of `journal_replay_test.go` (which holds no case
  with `provisioning` today): two mapping states that differ only in `options.provisioning`. All to `["web"]`
  narrows and the reverse does not; `["web", "team-*"]` to `["web"]` narrows and the reverse does not; nil against
  a value never narrows. One replay case in the file's existing setup: the entry of a narrowed choice ends as
  `applied` with the narrow value stored. Tier: unit (pure comparator, microseconds) plus one case at the tier the
  file's replay cases already run at; data: two records of a few hundred bytes; no CI leg gains a measurable second.
- **Dependencies:** R-CI-020, R-CI-040, R-HA-054, Q-CI-68, Q-CI-127, Q-CI-128; documented neighbours H-2981 and
  H-2982 (what a provisioning pipeline may do while its choice stands). Round 1 listed the file as not read.

<a id="sr-173"></a>

### SR-173: A repositories template counts the slash between project and key as its anchor

- **Severity / CWE:** Low / CWE-20
- **Status:** Confirmed (code and tests read; the rule compared with R-CI-014 of `docs/spec/ci-federation.md:1634-1639`;
  no exchange run)
- **Fixed:** 2026-12-24, by the change "a CI mapping no longer lets a claim alone choose the project or the repository, and CI
  snippets quote every stored value" (package SRL-CITEMPLATE-1; R-CI-014, Q-CI-200). The literal text beside a claim must stand
  in the same part of `<project>/<key>`; the slash is no anchor any more, and such a template is refused at the save with
  `template_unanchored`. Unit tests hold it. A mapping saved in the refused form is not converted.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/ci/claims/template.go:349-369` (`Template.Anchored`, `anchorAt`);
  `internal/ci/claims/check.go:322-331` (`checkRepositories`)
- **Description:** R-CI-014 demands a literal character next to each substitution "within the same part: in a system
  mapping the project part and the key part of `<project>/<key>` count separately", and names `{{ … }}/npm-releases`
  as a template the rule must refuse, because a claim value alone would pick the project. `anchorAt` accepts any
  literal piece that holds one character other than `*` and `?`. The separator `/` is such a character. So
  `{{ a }}/npm-releases`, `web/{{ a }}` and `{{ a }}/{{ b }}` all pass `template_unanchored`. The later check parses
  the skeleton with a stand-in (`a0/npm-releases`), which only proves the shape. The test table
  (`template_test.go:203-216`) holds no case with a `/`.
- **Trigger condition:** A holder of `ci:write` saves a system-tier mapping whose inline grant has such a selector.
  Afterwards any job that matches the mapping and whose claim value (a project or group slug, a ref name) equals an
  existing project key or repository key gets the grant's actions there. The value must match `^[a-z0-9._-]+$`.
  On a public issuer a write still needs a pin, so the person who chooses the value is someone inside the pinned
  tenant (a group member who names a subgroup or project).
- **Impact:** The guard that should stop an administrator's template from letting a CI user choose the project or
  the repository does not hold for system mappings. Only the warning `repository_template_unconstrained` is left,
  and a `require` filter silences it. Result: read or write in a project the mapping's author did not mean.
- **Fix recommendation:** Judge the anchor per part. Split the template's pieces at the first literal `/`; a
  substitution is anchored only by a literal character other than `*`, `?` and `/` that lies in the same part and
  directly beside it.
  ```go
  // anchorAt: the neighbour piece, cut at the '/' nearest to the substitution
  lit := t.pieces[i].literal
  if before {
      lit = lit[strings.LastIndexByte(lit, '/')+1:]
  } else if j := strings.IndexByte(lit, '/'); j >= 0 {
      lit = lit[:j]
  }
  return strings.ContainsFunc(lit, func(r rune) bool { return r != '*' && r != '?' })
  ```
- **Regression test:** `internal/ci/claims`, table of `TestR_CI_014_TheAnchorOfARepositoriesTemplate`: add
  `{{ x }}/npm-releases`, `web/{{ x }}`, `{{ x }}/{{ y }}` (all not anchored) and `acme-{{ x }}/npm-releases`,
  `web/{{ x }}-releases` (anchored). Pure function, microseconds.
- **Dependencies:** R-CI-014, Q-CI-29

<a id="sr-174"></a>

### SR-174: One address can hold the docs search's request slots with slow request bodies

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (order of the gate and the server's timeouts read; not verified: whether the chart's Ingress
  buffers request bodies before the pod, and how the timeouts act on HTTP/2 streams)
- **Fixed:** 2026-12-24, by the change "a model endpoint or documentation search that sends without end is cut off, and slow
  requests no longer block the documentation search" (package SRL-AGENT-1; R-AGENT-022, Q-AGENT-74). The public documentation
  search reads the bounded body first and takes one of its 16 places only then, so a caller that sends slowly waits alone; the
  server's read timeout bounds it. The builder's unit test sends a slow body beside a complete request. Not checked: whether an
  edge in front of the documentation search buffers request bodies.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/docssearch/endpoint.go:210-241` (`gate.ServeHTTP`);
  `cmd/quader-docs-search/serve.go:236-246` (`newServer`); `internal/docssearch/limit.go:16-27` (defaults)
- **Description:** The gate takes a token, then one of the 16 slots, and only then reads the body
  (`io.ReadAll` at line 224). The slot is held while the body arrives. The server's `ReadTimeout` is 30 s. The burst
  of one address is 20 and it earns 0.5 tokens a second, so 15 tokens in 30 s. One address that sends 16 requests
  with their headers and withholds the bodies holds all 16 slots for 30 s and can renew about 15 of them in every
  following 30 s. The table of `docs/security/agent.md:212-220` names the bucket as the bound against one caller's
  loop and the slot cap as the bound of the embedding's CPU; H-3903 covers a caller with many addresses only.
- **Trigger condition:** Anyone who reaches `/mcp` of `quader-docs-search`, without a credential, from one address.
  No payload is needed: a request whose body is announced and not sent.
- **Impact:** Other callers get `503` while it lasts: the assistants of the installations that search this endpoint
  lose the manual. No data is exposed.
- **Fix recommendation:** Read the bounded body (16 KiB) before the slot is taken, with a short deadline of its own
  (`http.NewResponseController(w).SetReadDeadline(time.Now().Add(5*time.Second))`), and take the slot only around
  the MCP handler. The slot then bounds what it is meant to bound, the embedding.
- **Regression test:** `internal/docssearch`: a handler test with `MaxConcurrent: 1` sends one request whose body
  reader blocks, then a second complete request, and expects the second to be served, not `503`. Bytes, milliseconds.
- **Dependencies:** H-3903 (`docs/security/agent.md`)

<a id="sr-175"></a>

### SR-175: The CI snippet writes a pinned branch, an environment and the audience into YAML without quoting

- **Severity / CWE:** Low / CWE-116
- **Status:** Confirmed (the path from the stored mapping and issuer to the rendered text read; the save rules of a
  literal and of an audience read; not verified: a rendered snippet, and how each CI system reads the result)
- **Fixed:** 2026-12-24, by the same change as SR-173 (package SRL-CITEMPLATE-1; R-CI-027, Q-CI-201). The audience, a pinned
  branch and a pinned environment are double-quoted YAML in every snippet, the examples too. A unit test reads the snippets back
  as YAML. How GitLab reads a branch with a double quote inside its `if` expression was not tried (SRF-GITLABIF-1).
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/ci/mappings_snippet_providers.go:180-191` (`pinned`), `:223-234` (GitHub `branches:`),
  `:243-244` (GitHub `environment:`), `:285-306` (Bitbucket branch key and `audiences:` item);
  `internal/ci/mappings_snippet.go:230` (GitLab `aud:`), `:409-411` (GitLab `environment:`);
  `internal/ci/claims/condition.go:645-654` (`checkLiteral`); `internal/ci/issuers_validate.go:279-282`;
  `internal/api/v1/ci_snippets_api.go:31-33` (the comment that the text is made of validated names)
- **Description:** The snippet is a YAML file a person copies into a pipeline. Three values in it come from stored
  data and are written with `%s`: the branch and the environment a mapping pins (the string of a top-level `equals`
  leaf on the profile's ref or environment claim) and the issuer's first allowed audience. A literal of a condition
  is bounded to 1024 characters and to a scalar, with no rule on its characters; an audience only must not be empty.
  A value with a line break, a `#`, a `]`, a `,` or a `: ` therefore changes the structure of the rendered file:
  further keys, list items or a comment that hides the rest of the line. Other values of the same file are safe:
  the mapping's name and the base URL go through `%q`, the GitLab rule quotes the branch with `%q`, and the GitHub
  audience is query-escaped. The handler's comment says the text holds validated names only; these three are not.
- **Trigger condition:** Someone who may write a mapping (a holder of `ci:write`, a project's Owner or Maintainer,
  a delegate in its tier) saves a condition whose ref or environment literal holds YAML syntax; for the audience, a
  holder of `ci:write` on the issuer. Another person who may read the snippet (an auditor with `ci:read`, another
  Maintainer, the Owner) copies it into a repository's pipeline file. The picker refuses texts with a line break
  (`mappings_pick.go`), a direct PUT does not.
- **Impact:** The reader's pipeline gets keys or steps the reader did not see as such in a file that says "It holds
  no secret" and comes from Quader. What the added lines can do is bounded by the CI system and by a review of the
  copied file. No effect inside Quader.
- **Fix recommendation:** Quote every stored value that goes into YAML, and refuse to render one that no CI system
  could mean.
  ```go
  // yamlScalar is a double-quoted YAML scalar; JSON strings are valid YAML flow scalars.
  func yamlScalar(s string) string { b, _ := json.Marshal(s); return string(b) }

  // a pinned value with a control character is no branch or environment of any CI system
  func snippetSafe(s string) bool { return !strings.ContainsFunc(s, unicode.IsControl) }
  ```
  Use `yamlScalar` for `aud:`, `environment:`, the items of `branches: [...]`, the Bitbucket branch key and the
  audience item; answer 422 for a snippet whose pinned value or audience fails `snippetSafe`. Refusing control
  characters in `allowedAudiences` at the save is a cheap second line.
- **Regression test:** `internal/ci`, beside the snippet tests: a mapping whose ref literal and whose environment
  literal hold a line break and `: `, and an issuer whose audience holds ` #`; render every kind; parse the result
  as YAML and assert the top-level keys and the job's keys are the same set as for a plain value. Tier: unit, pure
  rendering, milliseconds; data: three strings; no measurable CI time.
- **Dependencies:** R-CI-027 (the snippet), R-API-035; none of the documented gaps covers it
  (`docs/security/ci-federation.md:260` says only that the snippet holds no token).

<a id="sr-176"></a>

### SR-176: An answer of the model endpoint or of the docs search is held in memory without a size bound

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (the loop, the endpoint client, the docs client, the outbound defaults and the two libraries'
  readers read; not verified: the pods' memory limits, and whether the library also reads an error body whole)
- **Fixed:** 2026-12-24, by the same change as SR-174 (package SRL-AGENT-1; R-AGENT-001, R-AGENT-003, R-AGENT-020, Q-AGENT-73)
  and by the change "a model endpoint can no longer use up a replica's memory with one event or an error, and the connection
  test finds a model beyond the first thousand" (package SRF-AGENTEVENT-1; R-AGENT-007, Q-AGENT-75 to Q-AGENT-77). Quader reads
  at most 64 MiB of the model endpoint in one turn or one connection test, 2 MiB and 16,384 values in one event, 2 MiB of text
  and tool calls in one turn and 64 KiB of an error's body; one answer of the documentation search is read to 1 MiB, and at most
  32 tool calls of one message run. The builders' tests lower the bounds; neither ran a real model server. What stays is H-5047:
  what a turn holds is bounded and not charged to the replica's memory guard. What Quader's own tools and the documentation
  search put into one turn is SRF-AGENTHELD-1's.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/agent/loop.go:329-362` (`call`: the accumulator grows with every chunk), `:268-276` (no
  bound on the tool calls of one model message); `internal/agent/model.go:36-63` (`endpointDoer`, `countedBody`
  counts and never stops); `internal/agent/docs.go:41-67` (`MCPDocs.Call`); `internal/agent/endpointcheck.go:180-186`
  and `:255-263` (the same two calls in the endpoint test); `internal/outbound/factory.go:320-333` (`defaults`: a
  time bound per purpose, no size bound); third-party readers: go-sdk v1.9.1 `mcp/streamable.go` (`handleJSON`
  reads the body with `io.ReadAll`), openai-go v4.11.0 `packages/ssestream/ssestream.go:37` (32 MiB a line)
- **Description:** A turn's request is bounded (1 MiB), a read tool's answer is bounded (1 MiB, then 32 KiB for the
  model), and the turn has 120 s and ten model calls. The answers that come from outside are not bounded in size.
  A streamed completion is added chunk by chunk to `openai.ChatCompletionAccumulator` until the stream ends; the
  bytes are counted for the budget and compared with nothing. The docs search's answer is read whole by the MCP
  client and all its text content is joined before the loop cuts it to 32 KiB. The outbound client of the purpose
  `docs_search` has 30 s overall and `agent_model` a header timeout; neither limits bytes. One model message may
  also carry any number of tool calls, and each runs a read.
  This answers round 1's open note on `MCPDocs.Call`.
- **Trigger condition:** The operator of the model endpoint an administrator configured, or of the docs search
  address (`agent.docs_search_url`, by default a central endpoint, H-3908), or whoever answers in their place,
  sends a very large answer. Every turn of a signed-in user, and of a visitor where the anonymous switch is on,
  makes these calls; several turns run at once.
- **Impact:** Memory of the replica that serves the turn grows with what the other side sends within the time
  bound, per running turn. On a fast link that is enough to end the pod on its memory limit, which interrupts the
  UI and the API it serves. No data leaves, and the party that can do it is one the administrator chose (H-3900),
  which is why this is Low.
- **Fix recommendation:** Stop reading at a bound, where the bytes are already counted.
  ```go
  // countedBody: fail the call once the answer passes the bound of one call
  func (b *countedBody) Read(p []byte) (int, error) {
      n, err := b.ReadCloser.Read(p)
      if b.n.Add(int64(n)) > b.max {
          return n, errAnswerTooLarge
      }
      return n, err
  }
  ```
  Give the docs client the same wrapper around its `http.Client` (a few MiB is far above a search answer), and
  bound the tool calls taken from one model message (for example 16; the rest answer as tool errors).
- **Regression test:** `internal/agent`: a stub endpoint that streams chunks past a lowered test bound ends the
  turn with `agent_model_failed`; a stub docs transport with a body past the bound gives the tool error, not the
  text; a model message with more tool calls than the bound runs only the bound. Tier: unit with `httptest`,
  milliseconds; data: kilobytes with the lowered bound; no measurable CI time.
- **Dependencies:** R-AGENT-003, R-AGENT-009; H-3900 and H-3908 name the two operators as trusted with content,
  not with availability. The size bound could also live in `internal/outbound` (another module) for every purpose.

<a id="sr-294"></a>

### SR-294: The form-value redaction loops without end when a secret's pointer cannot be removed

- **Severity / CWE:** Info / CWE-835
- **Status:** Suspicion (the loop and both helpers read; with today's `api/openapi.yaml` no form input was found
  that reaches it: the schemas under `additionalProperties` with a `$ref` are read-side ones, checked by grep only)
- **Fixed:** 2026-12-25, by the change "the assistant can no longer be kept busy without end by a form value under an unusual
  key" (package SRI-AGENTTOOLS-1; R-AGENT-005). A form's values pass the one walk the API's answers pass, which removes a secret
  wherever the schema places it; the loop is gone. A unit test holds the key with a slash. No form of Quader had such a field.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/agent/tools/tools.go:553-562` (`redact`), `:565-584` (`removeAt`);
  `internal/agent/tools/secret.go:206-255` (`secretIn`)
- **Description:** `redact` asks `secretIn` for the pointer of the first secret member, removes it with `removeAt`
  and repeats until none is found. The loop has no bound and reads no context. `secretIn` builds the pointer as
  `at + "/" + name` without escaping, and `removeAt` splits it at `/`. A member name that holds a `/` is therefore
  never removed: `removeAt` walks into a member that does not exist and returns, `secretIn` finds the same member
  again. Such a name can only come from a free-keyed object (`additionalProperties` with a schema), since
  `described` drops every member no schema names. The values are the browser's report of the open form.
- **Trigger condition:** Dormant. It needs a form of `ui.json` whose input has a free-keyed object that is a secret
  itself or holds one (a map of secret headers, for example). Then any user who may chat, a visitor where visitors
  are on, sends such a view and asks for the form's state; the turn's goroutine spins past the turn's 120 s bound.
- **Impact:** None today. With such a schema: one CPU core per request until the process restarts.
- **Fix recommendation:** Let `secretIn` return the segments (`[]string`) instead of a joined pointer, and end the
  loop when a round removed nothing or after a fixed number of rounds:
  ```go
  for range 1024 { segs := secretIn(...); if segs == nil || !removeAt(values, segs) { break } }
  ```
- **Regression test:** `internal/agent/tools`: a registry over a test document with
  `additionalProperties: {$ref: SecretField}`; `formValues` with the key `a/b` returns within the test's timeout and
  without the member. Bytes, milliseconds.
- **Dependencies:** R-AGENT-005, H-3936

<a id="sr-295"></a>

### SR-295: A pin leaf with ignoreCase counts as a pin and as inside a delegation's IDs

- **Severity / CWE:** Info / CWE-178
- **Status:** Suspicion (the three functions read; not shown: an issuer whose ID claim tells two tenants apart by
  case alone. The built-in profiles pin numeric IDs, hex UUIDs or lower-case names)
- **Fixed:** 2026-12-25, by the change "a CI mapping's required pin with "Ignore case" on is refused, because a pin is compared
  exactly" (package SRI-CIPIN-1; R-CI-005, R-CI-010, R-CI-023, R-CI-032, Q-CI-850). Such a condition counts as no pin for a
  repository, a group, a branch, an environment, an identity or a delegation's ID, and the mapping editor says so beside it.
  Unit tests hold it.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/ci/claims/condition.go:669-682` (`Node.Pins`), `:715` (`PinsEquals`);
  `internal/ci/claims/delegation.go:72-86` (`pinsWithin`)
- **Description:** The pin rules accept an `equals` or `in` leaf on a pin claim and compare its literals with the
  allowed IDs byte for byte. None of them looks at the leaf's `ignoreCase`. At the exchange the same leaf folds
  case, so it admits more values than the save compared: a delegate's leaf `in: ["Team-A"]` with `ignoreCase` is
  "within" the delegation's `Team-A` and also matches a job whose claim is `team-a`.
- **Trigger condition:** A generic issuer whose pin claim is a case-sensitive string, and a second tenant whose ID
  differs by case only. The writer is a delegate (R-CI-023) or a Maintainer of a project.
- **Impact:** A mapping reaches the jobs of an ID its bound did not name. Not reachable with numeric IDs.
- **Fix recommendation:** In `Pins`, `PinsEquals` and `pinsWithin` skip a leaf with `IgnoreCase`; the save then
  answers `pin_required` or `outside_delegation` and the writer drops the modifier.
- **Regression test:** `internal/ci/claims`: `CheckDelegated` with a pin leaf that sets `ignoreCase` returns
  `outside_delegation` at `/match`; `Pins` of the same node is false. Pure, microseconds.
- **Dependencies:** R-CI-005, R-CI-023

<a id="sr-296"></a>

### SR-296: The single-use record of a subject token ends with a raised clock skew or the issuer's recreation

- **Severity / CWE:** Info / CWE-294
- **Status:** Confirmed (the cleanup statement, the table's foreign key and the bounds of the two settings read;
  no run)
- **Fixed:** 2026-12-25, by the change "an ID token a CI job has already used stays refused when an administrator raises the
  issuer's clock skew" (package SRI-CIREPLAY-1; R-CI-018, R-CI-030, Q-CI-250). The record of a used token is kept until its
  expiry plus 300 s, the largest clock skew an issuer can have, plus the retention. One row more in a test of the integration
  area `ci` holds it. What stays is H-5037: an issuer deleted and created again has forgotten the tokens it exchanged.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/meta/postgres/queries/ci_issuances.sql:128-138` (`CiReplayDeleteExpired`);
  `internal/meta/postgres/migrations/00026_ci_oidc.sql:102-111`; `internal/ci/issuers_validate.go:311-316`;
  `internal/config/ci.go:135`
- **Description:** The cleanup deletes a `jti` row once `subject_expires_at` + the issuer's clock skew as it is now
  + the retention has passed. The exchange accepts a token until `exp` + the skew as it is then. An issuer write
  that raises the skew by more than the retention (possible only with `retention_after_expiry` below 5 min; the
  default is 15 min, the skew at most 300 s) makes a token whose row is gone valid again. The rows also go with
  their issuer (`ON DELETE CASCADE`), so an issuer deleted and created again with the same `iss` accepts a token it
  has used, for the rest of that token's lifetime.
- **Trigger condition:** A holder of `ci:write` changes the issuer, and someone holds a subject token that was
  already exchanged and is still inside `exp` + skew. Minutes, non-default settings for the first case.
- **Impact:** One more Quader token for the same job identity, inside the mapping's grants. No wider rights.
- **Fix recommendation:** Let the cleanup wait for the largest skew an issuer can have (300 s) instead of the
  current one, and refuse a `retention_after_expiry` below it or document the bound. For the recreation: keep the
  rows by `iss` text, or say in `ci-federation.md` that recreating an issuer forgets its single-use records.
- **Regression test:** `internal/ci` integration tier that exists for the replay table: use a `jti`, run the cleanup
  at `exp + old skew + retention + 1 s`, raise the skew, exchange again, expect `replayed` or `expired`. One row.
- **Dependencies:** R-CI-018, Q-CI-51

<a id="sr-297"></a>

### SR-297: A stored assistant key follows the endpoint to another port of the same host

- **Severity / CWE:** Info / CWE-346
- **Status:** Confirmed (both comparisons read; the chosen rule is "the same host", Q-AGENT-28)
- **Fixed:** 2026-12-25, by the same change as SR-126 (a rider of the package SRL-CREDHOST-1; R-AGENT-001, Q-AGENT-28 amended).
  A stored key stays only at the same scheme, host and port, for a save and for a test. A unit test and a case of the
  integration area `agent` hold it.
- **Module:** CI federation, the assistant, documentation search
- **Location:** `internal/agent/settings.go:368-373` (`applyKey`), `:620-626` (`StoredKey`)
- **Description:** A write or a connection test keeps the stored key when the new endpoint's `Hostname()` equals the
  old one. Port and scheme are not compared, while the transport sends the key to the endpoint's origin only
  (`endpointDoer`, scheme and host with port). So a holder of `settings:write` who never saw the key can point the
  endpoint at another port of the same host and have the key sent there, by a turn or by the test.
- **Trigger condition:** A holder of `settings:write`, and a listener on another port of the same host name that
  this person reads (for https with a certificate the trust accepts; for `localhost` any local port over http).
- **Impact:** The key, which the API never returns, reaches another service on that host. Narrow: it needs a host
  shared by several services.
- **Fix recommendation:** Compare the origin, as the transport does: scheme, host and effective port. A change of
  any of them answers `value_needed` at `/apiKey`.
- **Regression test:** `internal/agent`: `Store.Update` from `https://h.example/v1` to `https://h.example:8443/v1`
  without a key answers 422 with the reason `value_needed`; the same for `StoredKey`. In the package's store tests.
- **Dependencies:** Q-AGENT-28, R-AGENT-001

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-2885 (`docs/spec/ci-federation.md`) | a GitHub `pull_request` job of a fork with write tokens on carries no fork sign; only `pull_request_target` is refused | Low | `internal/ci/profile/table.go` (github `ForkEvents`), `internal/ci/claims/roles.go` (`ForkPipeline`) |
| H-2884 (`docs/spec/ci-federation.md`) | `workflow_run` after a fork's workflow is not refused | Low | `internal/ci/profile/table.go` |
| H-25 (`docs/spec/ci-federation.md`) | a subject token of an issuer without single use (GitLab's default) can be exchanged again inside its lifetime; the `qdr_cit_` token is a bearer token | Low | `internal/ci/exchange_tx.go` (`replay`), `internal/ci/profile/table.go` (`SingleUse`) |
| H-411 (`docs/security/ci-federation.md`) | discovery and a `jwks_uri` of the discovery document on any https host are fetched through the egress policy; the host of a failed fetch stands in `last_error` | Low | `internal/ci/keys_fetch.go` |
| H-420 (`docs/security/ci-federation.md`) | with `expose_reason` on, a refusal's reason tells which `iss` is trusted | Low | `internal/api/v1/ci_exchange.go` |
| H-2572, H-2573 (`docs/security/ci-federation.md`) | Jenkins, CircleCI, Buildkite, Bitbucket assert no protection; Jenkins names its repository by `sub`, a job URL | Low | `internal/ci/profile/table.go` |
| H-2859, H-2860 (`docs/security/ci-federation.md`) | the triggering user is whoever the CI system names; `mapping_only` leaves an unknown user's job with the whole mapping | Low | `internal/ci/exchange_derived.go:121-149` |
| H-2858 (`docs/security/ci-federation.md`) | claim groups follow the job's group claim | Low | `internal/ci/exchange_derived.go:165-225` |
| H-3566, H-2982 (`docs/security/ci-federation.md`, spec) | who may push the pinned branch acts as the project's Owner, or provisions the installation | Medium | `internal/ci/mappings_provisioning_project.go`, `internal/ci/claims/provisioning.go` |
| H-3903, H-3901, H-3902 (`docs/security/agent.md`) | the docs search's slots and buckets: many addresses, one NAT, one bucket set per pod | Low | `internal/docssearch/limit.go`, `internal/docssearch/endpoint.go` |
| H-3908 (`docs/security/agent.md`) | the query of `search_docs` is the model's text; after an injected instruction it can hold what a read returned (512 characters a query), and it goes to the docs search's operator | Low | `internal/agent/loop.go` (`dispatch`), `internal/agent/docs.go:41-67` |
| H-3904, H-3905 (`docs/security/agent.md`) | a text a tool read can prepare a form or put data into a link the user clicks | Low | `internal/agent/loop.go`, `internal/agent/tools/tools.go` |
| H-3936 (`docs/security/agent.md`) | free objects of a read's answer are filtered by member name only | Low | `internal/agent/tools/secret.go:289-336` |
| H-3900 (`docs/security/agent.md`) | the model endpoint's operator reads every tool result; `ui_state` passes the browser's view beside the filtered form values | Low | `internal/agent/tools/tools.go:444-455` |
| H-3954, H-3953 (`docs/security/agent.md`) | visitors share one day budget and one bucket per address | Low | `internal/agent/usage.go`, `internal/agent/loop.go` (`Admit`) |
| H-410 (`docs/security/ci-federation.md:518`) | an issuer administrator learns from `ca_bundle_ref` which files exist on a replica | Low | `internal/ci/keys_fetch.go` (`validBundleRef`, `bundleFile`) |
| H-411 (`docs/security/ci-federation.md:529`), H-282 and H-3924 (`docs/security/egress.md:381`, `:491`) | the connection test of an issuer and of the assistant's endpoint tells an administrator what it sees of an allowed address, with the first bytes of a failed stage's answer | Low | `internal/ci/issuers_test_connection.go`, `internal/agent/endpointcheck.go` |
| H-408, H-409 (`docs/security/ci-federation.md:502`, `:510`) | a writer on `ci_issuer_keys` can plant a key; a rotated key can be delayed on one replica | Low | `internal/ci/keys_store.go`, `internal/ci/keys_source.go` |
| H-416 (`docs/security/ci-federation.md:537`) | the request count of an issuance record leaves out reads that are not audited | Info | `internal/ci/issuances.go` |
| H-419 (`docs/security/ci-federation.md:546`) | a flood from many addresses writes one denial row per address, up to the buffer's 10000 keys a replica | Low | `internal/ci/exchange_denials.go` |
| H-2575 (`docs/security/ci-federation.md:611`) | a mapping's labels are what its writer says | Info | `internal/ci/mappings_validate.go` (`labelFields`), `internal/ci/mappings_pick.go` |
| H-2856, H-2857 (`docs/security/ci-federation.md:622`, `:635`) | who controls a delegate group writes the delegation's mappings; a Maintainer's mapping outlives the role | Low | `internal/ci/delegations.go`, `internal/ci/mappings_write.go` |
| H-2981 (`docs/spec/ci-federation.md:7099`) | what a provisioning pipeline writes (mappings, delegations, policies) outlives its token | Medium | `internal/api/v1/ci_provisioning_api.go`, `api/openapi.yaml` (`x-quader-ci: provisioning`) |
| H-3955 (`docs/security/agent.md:341`) | a turn admitted before its user was put on the deny list runs to its end, at most 120 s | Info | `internal/agent/access.go` (`Decide`), `internal/agent/loop.go` |
| H-3907 (`docs/security/agent.md:302`) | a signed-in user can spend the model endpoint on anything within the daily limit | Low | `internal/agent/loop.go`, `internal/api/v1/agent_usage_api.go` |
| H-2472 (`docs/security/documentation.md:134`) | the files below `/docs/_/` carry no Content-Security-Policy | Info | `internal/docserver/docserver.go` (`serveFile`) |

## Checked and found sound

| Defence | Where |
|---|---|
| Exchange refuses before the body by address; body bounded; duplicate parameters refused; errors are OAuth bodies with `no-store` | `internal/api/v1/ci_exchange.go`, `internal/ci/exchange_service.go:133-146` |
| The address and subject limiters are always wired (no typed-nil case) | `internal/app/wire_ci.go:153`, `:191-195` |
| Subject token: size bound, compact JWS only, unsecured and nested refused, no duplicate JSON members | `internal/ci/subject/subject.go` (`Parse`) |
| `iss` exact map lookup, unique in the schema; verified `iss` compared byte for byte | `internal/ci/issuers_read.go` (`Resolve`), `00026_ci_oidc.sql:22`, `subject.go` (`Verify`) |
| Algorithm in the issuer's list and in the supported set; never `none` or HMAC; at most 10 keys tried per `kid` | `internal/ci/subject/subject.go`, `internal/ci/issuers_validate.go` |
| Audience required and exclusive by default; `exp`, `nbf`, `iat` with a skew of 0 to 300 s; request `audience` must be the base URL | `internal/ci/subject/subject.go`, `internal/ci/exchange_request.go` |
| Discovery: `issuer` of the document must equal the issuer; https only, also after 3 redirects; answer size bound; egress policy client | `internal/ci/keys_fetch.go` |
| JWKS reduced to public members, at most 100 keys; a key-location change empties the stored set in the same transaction | `internal/ci/keys_jwks.go`, `internal/ci/issuers_trust.go:35-45` |
| Single use: `jti` claimed under a lock, counted in the issuing transaction; issuer version compared under `FOR SHARE` with re-verification | `internal/ci/exchange_tx.go` |
| Glob: `*` and `?` never cross `/`, whole value must match; regex anchored as `^(?:…)$` after compiling alone | `internal/ci/claims/glob.go`, `internal/ci/claims/regex.go` |
| Template values: `^[a-z0-9._-]+$` for repositories, glob characters escaped for packages and paths, empty value is a render error; a render failure never falls through | `internal/ci/claims/template.go`, `internal/ci/select.go` |
| Fork guard before any mapping, fails closed on a non-scalar fork claim | `internal/ci/claims/roles.go`, `internal/ci/select.go` |
| A Maintainer grants only what it holds; a qualified selector is refused in a project's context | `internal/ci/claims/own_rights.go`, `internal/qname/selector.go:122-131` |
| Delegation: bounds checked in the write transaction; admission bound to issuer and ID; a doubled `tier` parameter is refused by the binder | `internal/ci/claims/delegation.go`, `internal/api/v1/authorize.go` (`ciDelegateAdmits`) |
| Provisioning: only with the scope item `admin`, pinned, protected ref only; a project's choice needs an Owner (fails closed without `ProjectAccess`), administers its own project, and `options.provisioning` is refused on the mapping routes | `internal/ci/claims/provisioning.go`, `internal/api/v1/ci_project_provisioning_api.go:133-142`, `internal/ci/claims/check.go:489-493` |
| Triggering user: the login provider's issuer must equal the CI issuer's; an inactive user fails the tier; claim groups never on a public issuer | `internal/ci/exchange_derived.go`, `internal/ci/issuers_trust.go:90-116` |
| Lifetime: minimum of request, mapping, issuer, `ci.token.max_ttl` and the subject token's rest | `internal/ci/ttl.go` |
| Use time: service accounts, triggering user and writer are read again per request from the principal cache | `internal/auth/ci_principals.go`, `internal/auth/issuer.go` |
| Connected accounts: flow cookie AES-GCM bound to the state, the session and the principal; PKCE where the kind has it; the access sealed with the session cookie; return path through `SafeReturnTo` | `internal/ci/account/flow.go`, `internal/ci/account/service.go` |
| Picker: keys validated (`ownerName`, numeric IDs, `PathEscape`), cursors by pattern, a provider's next URL never followed, answers bound to 2 MiB, error texts scrubbed; the UI takes `authorizeUrl` only with `https://` | `internal/ci/browse/*.go`, `web/src/app/features/ci/pipeline-picker.ts:206-210` |
| Assistant: a token credential takes no turn; history refuses system and developer roles; no tool writes; a read runs through the router and `authorize` with the turn's principal; path parameters escaped | `internal/api/v1/agent_api.go`, `internal/agent/history.go`, `internal/agent/tools/path.go` |
| Model endpoint: https, or http to loopback only; no user information; key only to the endpoint's origin; no redirect; key never returned | `internal/agent/settings.go:494-535`, `internal/agent/model.go`, `internal/agent/endpointcheck.go` |
| View block: one line per text, angle brackets and control characters removed, quoted, unknown routes not repeated, 4 KiB bound | `internal/agent/tools/view.go` |
| Docs search endpoint: two read-only tools, body 16 KiB, batch refused, `X-Forwarded-For` only from trusted proxies (prefix 0 refused), buckets bounded, queries parameterised, read-only transactions, page key and anchor by pattern | `internal/docssearch/endpoint.go`, `limit.go`, `tools.go`, `search.go` |
| Embedding model: files pinned by SHA-256 in an embedded list, verified through `os.Root` before any is read; no downloader in the binary; the card's example checked | `internal/docssearch/granite/granite.go:121-153`, `:165-168` |
| Manual site: `html/template` with escaping, a strict CSP with a nonce, error page values escaped; the public site reads only two operator files named by flags | `internal/manual/site.go`, `cmd/quader-docs/main.go:191-200` |
| Ansible documentation search: scope from the caller's readable repositories, wiki right per version, bounded text and terms | `internal/api/v1/docs_search_api.go` |
| Issuer handlers are thin; a create prepares the fetch outside the transaction; the test takes the body, a budget and streams stages; a failed create rule stops before anything is sent | `internal/api/v1/ci_issuers_api.go`, `internal/ci/issuers_test_connection.go` |
| Issuer writes under `FOR UPDATE`; name, kind and issuer URL never change, also not through the declared configuration; a disable, a switch to public and a delete revoke tokens; a key location change empties the keys | `internal/ci/issuers_write.go`, `internal/ci/issuers_declared.go` (`sameIdentity`) |
| Key fetch: https also after redirects, error text kept inside, failure recorded as class, status and host only; stored set written under the row lock, a later fetch wins; unknown `kid` throttled per issuer | `internal/ci/keys_fetch.go`, `keys_store.go`, `keys_task.go`, `keys_source.go` |
| Replay of issuers: subject found by ID under the issuer's lock, the name re-checked; records read strictly (no unknown or missing member, round trip equal); the merged record must pass the API's validation; every field of the issuer table compared | `internal/ci/journal_replay.go:110-311` |
| Replay of mappings, grants part: pure removal per kind, emptied lists never narrow, condition, priority and enabled must be equal, a disable suspends the later mappings of the tier | `internal/ci/journal_replay.go:328-646` (the options part is the first finding) |
| Own accounts and the picker need a UI session with its cookie (403 otherwise), so a token and the assistant's cookie-less reader never reach them; admin list and disconnect by `identities:read` and `identities:write` | `internal/api/v1/ci_accounts_api.go`, `ci_browse_api.go`, `internal/api/v1/agent_api.go:417-464` |
| Provider answers bounded (64 KiB tokens, 2 MiB lists), refresh token never decoded, errors carry no body; keys and cursors by pattern, `PathEscape`, a provider's next URL never followed | `internal/ci/account/kinds.go`, `declared.go`, `clients.go`, `internal/ci/browse/browse.go`, `bitbucket.go`, `forgejo.go` |
| Scope: at most 50 items, never `manage`, `admin` only alone; narrowing keeps a grant's actions only where the item may overlap and the stored token scope is the exact ceiling | `internal/ci/claims/scope.go`, `selector.go`, `internal/ci/exchange_scope.go` |
| Frozen bundle limits per tier; claim groups only in the system tier, never on a public issuer, allowed globs need a literal; the triggering user's login provider must have the CI issuer's URL | `internal/ci/claims/grants.go`, `derived.go` |
| Issuance records: `tokens:read`; the project view drops other tiers' contributions, names, scope, JTI, actor, address, user agent and a fixed list of personal claims; cursor validated, limit clamped | `internal/api/v1/ci_issuances_api.go`, `internal/ci/issuances.go`, `issuance.go` |
| A Maintainer changes or deletes only a mapping that, as stored and as sent, is within its own rights, policy bindings counted; a missing `ProjectAccess` gives the stricter path | `internal/api/v1/ci_project_api.go` (`ownRights`), `internal/ci/mappings_write.go:150-190`, `:590-600` |
| Mapping body: bounded, strict members, `options.provisioning` refused, the condition through the engine's parser; quotas per issuer and per tier under the issuer's lock; a live replace of a choice always ends its tokens | `internal/api/v1/ci_mappings_api.go:77-136`, `internal/ci/mappings_write.go` (`createTx`, `replaceTx`, `widens`) |
| Delegations: bounds validated, narrowing refused while mappings fall outside, delete cascades with revocation, the delegated dry run sees its tier only | `internal/api/v1/ci_delegations_api.go`, `internal/ci/delegations.go` |
| Provisioning routes: `roles:write` declared plus `requireCIWrite`, no `x-quader-ci` on these writes; a narrowed choice is admitted only on a path whose project it covers and fails closed elsewhere | `internal/api/v1/ci_provisioning_api.go` |
| Policy bindings: a project mapping sees its project's policies only, an unknown policy answers like a foreign one, a new binding gets `read`; a policy write that would widen a mapping past the save rules is refused | `internal/ci/mappings_bind.go`, `mappings_read.go`, `policy_guard.go` |
| Dry run: claims as one JSON object without duplicate members, nothing issued, project and delegation runs limited to their tier | `internal/ci/mappings_evaluate.go` |
| Revocation in one transaction; an undecodable bundle revokes; a bulk revoke needs the issuer and one more filter; withdrawing an issuer from projects ends the project mappings' contributions | `internal/ci/revoke.go`, `internal/ci/issuers_availability.go` |
| Denial events bounded per replica (first event at once, a count a minute, 10000 keys, overflow key) | `internal/ci/exchange_denials.go` |
| Restore cut-off of single-use tokens lies on the refusing side | `internal/ci/restored.go` |
| Assistant admission: an anonymous caller needs the switch and an endpoint that admits anonymous requests; the deny list wins over the allow list and the switch; list entries resolved to principal IDs, at most `MaxListed` | `internal/agent/access.go` |
| Assistant loop: ten model calls, 120 s, tool results cut to 32 KiB, a read's answer bounded to 1 MiB, unknown tools and arguments are tool errors; the endpoint test bounds its keyless list to 1 MiB | `internal/agent/loop.go`, `bucket.go`, `reseal.go`, `tools/catalog.go`, `tools/ui.go`, `endpointcheck.go` |
| Usage list: `usage:read`, period by name or two dates, sorted and paged in process over a period's rows | `internal/api/v1/agent_usage_api.go` |
| Docs under `/docs/`: GET and HEAD only, pages and the search index behind the public-read gate, redirect target from the site's own section table, slots filled with a scheme of two values, a theme by pattern, the escaped version and a fresh nonce; assets by `fs.ValidPath`, shared files only with a hashed name | `internal/docserver/docserver.go` |
| Public docs site and docs search command: TLS required unless `--plain-http`, header and body timeouts, 16 KiB headers, logs without the peer's address, the reader role's name by pattern and `pgx.Identifier` | `cmd/quader-docs/main.go`, `cmd/quader-docs-search/main.go`, `serve.go`, `index.go`, `internal/docsite/handler.go`, `internal/docssearch/store.go` |
| Manual: raw HTML other than `details` and `summary` fails the load; links must point at a page and a heading of the manual; the index build is pure over the binary's own text | `internal/manual/render.go:58`, `:238-250`, `:376-409`, `internal/docssearch/embed.go`, `fuse.go` |
| Snippet answers are `text/plain` with `nosniff` and `no-store` | `internal/api/v1/ci_snippets_api.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| The go-sdk MCP server handler in stateless mode (GET, session headers, origin) behind `internal/docssearch/endpoint.go` | third-party code; it parses the public endpoint's requests after Quader's own bounds; only the client side (`handleJSON`) was read |
| `internal/ci/view.go` body (pipelines and reach, 642 lines) | function list and the filter read; it reads with `ci:read`, filters in process and writes nothing |
| `internal/api/v1/ci_mappings_api.go:196-662` (output shapes and the thin handlers), `internal/api/v1/ci_view_api.go` | function list and the tier parameter read; the decode path and the services behind them are read |
| `internal/manual/render.go` beyond the raw-HTML and link checks, `rules.go`, `illustrations.go`, `layout.html`, `pagesgen`; `internal/docsite/docsite.go`; how the operator's imprint and privacy files become pages of the public site | the binary's own Markdown; the two legal files are the operator's, named by flags |
| `internal/docssearch/chunk.go`, `granite/spdx.go`, `internal/agent/tools/uigen/main.go` | build-time code over own input; function lists only |
| The egress policy and the proxy handling behind the purposes `docs_search`, `agent_model`, CI keys and CI accounts | another module (`internal/outbound`); only `defaults` was read, for the size bound |
| The journal's own reading of an entry (signature, order, `journal.Env`) in front of the CI handlers | another module (`internal/journal`); only `ApplyUpdate` was read |

## Notes

**Round 1.**

- Policy: the default algorithm of a new issuer is RS256 alone (`issuers_validate.go:288`). The CI systems force RSA
  today, so this is no deviation the ecosystem does not force; an issuer that offers ES256 or EdDSA is used with it
  only when the administrator lists the algorithm.
- `secretSchema` and `secretIn` (`internal/agent/tools/secret.go`) do not look at `items`: an array whose items are
  secret strings would pass. No such schema is in `api/openapi.yaml` today (grep over `items:` blocks).
- `Registry.Answer` passes the body of an answer of status 300 and above to the model unfiltered
  (`tools.go:422-424`). These are problem documents; no secret member was seen in them, none was searched for.
- The docs search answer (`MCPDocs.Call`) is read whole before the loop cuts it to 32 KiB; its bound is the outbound
  client's, which was not read.

**Round 2.**

- Round 1 called nothing of the three findings' code sound; it listed `journal_replay.go`, the snippet files and the
  loop's streaming bounds as not read.
- `projectHiddenClaims` (`internal/ci/issuance.go`) is a fixed list of personal claims a project's view of an
  issuance record leaves out. A profile's extra claim that names a person or a machine and is not in the list
  (Buildkite's agent, if its profile snapshots one) would be shown to the project. Not traced per profile.
- `globHasLiteral` (`internal/ci/claims/derived.go`) counts `/` as a literal of an allowed glob of
  `groupsFromClaim`. Group names hold no `/` as far as read, so no finding. It is the same shape as
  [SR-173](#sr-173).
- The fetcher keeps one HTTP client per purpose, bundle reference and proxy choice and never drops one
  (`internal/ci/keys_fetch.go`). Only an issuer administrator adds entries; the growth is one client per distinct
  setting.
- A token request to a connected account's provider follows up to three https redirects; a 307 or 308 would repeat
  the body with the client secret at the new address. The provider is the one an administrator configured and
  holds that secret already; noted, no finding.
- Every GET operation below `/api/v1/` with a JSON answer becomes a read tool of the assistant by the catalogue's
  rule. The session-only routes stay out because the in-process reader builds a request without a cookie; a new
  session-only GET keeps that property only while it checks the cookie as `accountCaller` does.
