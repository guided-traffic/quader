# Security fixes · Low findings · group `backup-ci`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-BACKUP-1 | SRL-BAKTABLE-1 |
| SRL-CLI-1 | SRL-TERMINAL-1 |
| SRL-CI-1 | SRL-CITEMPLATE-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-157 | The audit log copy and the request log are INFO records that log.level warn or error silences | holds as reported | fix | SRL-LOG-1 |
| SR-158 | A restore sends requests signed with its blob-store or journal credential to the endpoint the manifest names | holds differently | ride | SRF-BAK-2, landed |
| SR-159 | A restore decompresses table files from the backup target without a bound on the decompressed size | holds differently | fix | SRL-BAKTABLE-1 |
| SR-160 | CLI reports print strings of a source registry and of backup manifests to the terminal with control characters | holds as reported | fix | SRL-TERMINAL-1 |
| SR-161 | Backup encryption accepts only classical X25519 age recipients although the linked age release has a hybrid one | holds as reported | fix | SRL-BAKENC-1 |
| SR-163 | The NuGet and Ansible importers publish an archive without comparing its own name and version with the listing | holds as reported | fix | SRL-IMPORT-1 |
| SR-165 | The copy's existence check takes any pool object of the listed size for the blob | holds as reported | fix | SRL-BAKTABLE-1 |
| SR-173 | A repositories template counts the slash between project and key as its anchor | holds as reported | fix | SRL-CITEMPLATE-1 |
| SR-174 | One address can hold the docs search's request slots with slow request bodies | holds as reported | fix | SRL-AGENT-1 |
| SR-175 | The CI snippet writes a pinned branch, an environment and the audience into YAML without quoting | holds differently | fix | SRL-CITEMPLATE-1 |
| SR-176 | An answer of the model endpoint or of the docs search is held in memory without a size bound | holds as reported | fix | SRL-AGENT-1 |

## Packages

### SRL-AGENT-1: An oversized answer of the model endpoint or of the documentation search ends the assistant's turn instead of filling a replica's memory, and slow uploads no longer block the documentation search for others.

- **Findings:** SR-174, SR-176
- **Size:** M (up to a day)
- **Wave:** 1
- **What is built:**
  1. Rule: the bytes a turn reads from the model endpoint are bounded at 64 MiB. Enforced in the body wrapper of internal/agent/model.go, which is always installed and fails the read once the turn's counter passes the bound. Decision: per turn, not per call: the counter is the turn's already, and one number then bounds what a turn can hold. 64 MiB is an estimate (a long answer of 100,000 streamed tokens at about 300 bytes a chunk is some 30 MiB), written down as such.
  2. The connection test uses the same wrapper with a counter per check, also for the model list with a key.
  3. The turn ends with agent_model_failed and a sentence that names the bound; the connection test names it at its stage.
  4. Rule: one answer of the docs search is bounded at 1 MiB (its largest page is 64 KiB of text, sent twice in the answer). Enforced by a transport around the docs client of internal/agent/docs.go, for the declared and the entered address; past it the call is a tool error without the answer's text.
  5. Rule: at most 32 tool calls of one model message are run; each further one is answered to the model with a tool error that says so, because the protocol wants an answer for every call. Decision: answer, not end the turn, so a model that fans out widely can go on in its next message. As built (Q-AGENT-73), a message that names more than 1,024 tool calls ends the turn.
  6. No setting for any of the three bounds, and no size option in internal/outbound.
  7. SR-174, rule: a slot of the docs search is held only while the MCP handler runs. gate.ServeHTTP of internal/docssearch/endpoint.go reads the bounded body and checks size and batch after the bucket and before the slot. Decision: no read deadline of its own; the server's ReadTimeout bounds a slow body, which now waits alone.
- **Where:** internal/agent/model.go (endpointDoer, countedBody, reason), internal/agent/loop.go (the bound of tool calls, the failure's sentence), internal/agent/docs.go (the transport), internal/agent/endpointcheck.go, internal/docssearch/endpoint.go (gate.ServeHTTP and its comment); tests beside each.
- **Tests:** Unit, internal/agent, with the existing stub endpoint and the bounds lowered for the test: a stream past the bound ends the turn with agent_model_failed and names the size; an error body past it does the same; a docs answer past its bound is a tool error without its text; a message with one tool call more than the bound runs the bound and answers every call. Kilobytes, milliseconds. Unit, internal/docssearch: a gate with one slot and a stub handler; a request whose body reader blocks, then a complete second request that is answered 200 and not 503; a request with an oversized body is answered 413 while the slot is taken; the existing case 'one more at once is 503' keeps a blocking handler. Bytes, milliseconds. No integration test added.
- **Gate:** Integration areas agent and docssearch.
- **Docs:** docs/spec/agent.md (R-AGENT-003: the bounds of a turn; R-AGENT-020: the bound of a docs answer; R-AGENT-022: the order bucket, body, slot), docs/security/agent.md (the flow and the table of the public endpoint; the bounds of what the model endpoint and the docs search can send), docs/developer/agent.md, docs/developer/docs-search.md.
- **Depends on / collides with, by its decider:** None. No package of the plan touches internal/agent or internal/docssearch.
- **What a user or administrator notices:** Nothing in normal use. A runaway model endpoint ends the turn with a sentence that names the 64 MiB bound; the connection test shows it at its stage. A caller that sends its request slowly no longer makes others get 503 from the documentation search.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-174** (holds as reported): One address can hold the docs search's request slots with slow request bodies

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: read the body before the slot is taken | gate.ServeHTTP reads the bounded body (16 KiB) and checks size and batch after the bucket and before the slot; the slot is held only around the MCP handler. The server's ReadTimeout of 30 s stays the bound of a slow body. | None for a client. A slow sender waits alone; a request with a body too large or a batch is answered 413 or 400 also while the pod is busy. | A reordering of existing lines; the slot then bounds what the page says it bounds. | Bodies waiting to arrive are no longer counted by the slots; each costs at most 16 KiB and a goroutine, and the bucket bounds them per address, as it already does for slow headers. |
  | B: A with a read deadline of its own | The same, with a deadline of 5 s for the body through http.ResponseController. | A client on a very slow line is cut earlier. | Frees the connection sooner. | Once the slot is not held the 30 s hurt nobody; the deadline must be reset afterwards and adds code without need. |
  | C: document it under H-3903 | One sentence. | None. | No code. | The fix is smaller than the sentence is worth. |

  **Chosen:** Option A: gate.ServeHTTP reads the bounded body and checks size and batch after the bucket and before the slot;
  the slot is held only around the MCP handler. No deadline of its own: the server's ReadTimeout stays the bound of a slow body.
  Package SRL-AGENT-1.

  **Why:** A reordering of existing lines; the slot then bounds what the security page says it bounds, the embedding. A separate
  5 s deadline adds code that nothing needs once no slot is held.

  **Checked in the code by the decider:** internal/docssearch/endpoint.go:210-241: the bucket, then the slot, then io.ReadAll of
  the body while the slot is held. limit.go: 16 slots, burst 20, 0.5 a second. cmd/quader-docs-search/serve.go:239-243:
  ReadHeaderTimeout 10 s, ReadTimeout 30 s; h2 is offered (:152). Pre-assessment right. Whether an edge in front buffers bodies
  was not checked and does not matter for the fix.

  **SR-176** (holds as reported): An answer of the model endpoint or of the docs search is held in memory without a size bound

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a bound where the bytes are already counted | The body wrapper of internal/agent fails the read past a maximum, always on: 32 MiB for one answer of the model (about 80,000 streamed tokens at some 400 bytes each, more than 120 s of a usual endpoint) and 1 MiB for one answer of the docs search (its largest page is 64 KiB), the latter through a transport around the docs client. The connection test uses the same wrapper. At most 32 tool calls of one model message are run; each further one answers the model with a tool error, since the protocol wants an answer for every call. | Nothing in normal use. A runaway endpoint ends the turn with agent_model_failed and the sentence that the answer was larger than 32 MiB; the connection test names it at its stage. | One small wrapper covers streams, whole answers and error bodies of both libraries; no setting. | The number is a judgement; an extremely fast endpoint with a very long answer could meet it. |
  | B: a size bound per purpose in internal/outbound | A client option that bounds every answer's body, with a default per purpose. | The same, for more callers. | One mechanism for every outbound document. | The proxy's downloads must be exempt and every purpose needs its number; much wider than this finding. |
  | C: document it under H-3900 and H-3908 | The two operators are trusted with availability too. | None. | No code. | The docs search is by default a central endpoint outside the installation; one outside party should not be able to stop a replica. |

  **Chosen:** Option A with the bound per turn: the body wrapper of internal/agent is always installed and fails the read once
  the bytes read from the model endpoint in one turn pass 64 MiB (the connection test: per check); the docs client reads through
  a transport that fails an answer past 1 MiB; at most 32 tool calls of one model message are run, each further one is answered
  to the model with a tool error. The turn ends with agent_model_failed and a sentence that names the bound. No setting. Package
  SRL-AGENT-1.

  **Why:** The counter is already where every read of both libraries passes, so a limit there covers streams, whole answers and
  error bodies. A general size option in internal/outbound is much wider than the finding; documenting it would leave one
  outside party (the central docs search by default) able to stop a replica.

  **Checked in the code by the decider:** internal/agent/model.go:52-61 countedBody counts and never stops, and is installed
  only when a counter is given; loop.go:340-351 feeds every chunk to the accumulator; :268-276 runs every tool call of a
  message; docs.go:41-67 joins all text of the docs answer; endpointcheck.go:180,238 use the same Doer without a counter. go-sdk
  v1.9.1 streamable.go reads bodies with io.ReadAll; openai-go v4.11.0 requestconfig.go:805,847 reads whole answers and error
  bodies; its SSE scanner takes lines up to 32 MiB. Pre-assessment right on the code. One correction: the counter the wrapper
  would compare is the turn's (loop.go:320 hands &st.got to every call of the turn), so its bound is per turn, not 'for one
  answer'. And bytes alone do not bound the tool calls: 64 MiB of stream can name several hundred thousand calls, each answered
  with up to 32 KiB.


### SRL-CITEMPLATE-1: A CI mapping can no longer let a claim choose the whole project or repository, and CI snippets quote every stored value.

- **Findings:** SR-173, SR-175
- **Size:** S (half a day)
- **Wave:** 2
- **What is built:**
  1. Rule (R-CI-014 as written): in a repositories template each claim substitution needs a literal character other than * and ? beside it within its own part of <project>/<key>. Enforced in anchorAt (internal/ci/claims/template.go): the neighbouring literal is cut at the '/' nearest to the substitution before it is judged. The save answers the existing 422 template_unanchored; its message in check.go and its sentence in internal/errs/codes.go say 'within the same part of project/key'.
  2. Decision: no conversion of stored mappings and no check at the exchange; the stage rule owes none.
  3. Rule: every value of stored data that a CI snippet writes into YAML is a double-quoted scalar. One helper (the JSON form of the string without HTML escaping) in internal/ci, used for aud, environment, each branch of GitHub's list, Bitbucket's branch key and audience item, and GitLab's whole 'if' text of provisioningRules.
  4. Example values (main) are written the same way, so a snippet's form does not depend on what is pinned.
  5. Decision: no value is refused, at the snippet or at the save: quoting leaves nothing to defend, and a snippet that cannot be shown helps nobody.
  6. The comment of internal/api/v1/ci_snippets_api.go that calls the text 'validated names only' is corrected. The fakes under web/src/app/api/testing change only if a UI test compares the text.
- **Where:** internal/ci/claims/template.go, internal/ci/claims/check.go, internal/errs/codes.go, internal/ci/mappings_snippet.go, internal/ci/mappings_snippet_providers.go, internal/api/v1/ci_snippets_api.go (comment); tests in internal/ci/claims/template_test.go and internal/ci/mappings_snippet_test.go.
- **Tests:** Unit, internal/ci/claims: five rows in the table of TestR_CI_014_TheAnchorOfARepositoriesTemplate ({{ x }}/npm-releases, web/{{ x }}, {{ x }}/{{ y }} not anchored; acme-{{ x }}/npm-releases, web/{{ x }}-releases anchored); microseconds. Unit, internal/ci/mappings_snippet_test.go, which already parses each snippet as YAML: for the three CI systems a ref literal, an environment and an audience holding a line break, ': ', ' #', ',' and ']' give the same set of keys as plain values, and the parsed value equals the stored one; milliseconds. The expected texts of the existing snippet tests change. No integration test added.
- **Gate:** Integration area ci; the generators (error-code reference).
- **Docs:** docs/spec/ci-federation.md (R-CI-014: a note that the rule is enforced per part; the examples of R-CI-027 and R-CI-028), docs/security/ci-federation.md (what a snippet holds: stored values are quoted), docs/developer/ci-federation.md, docs/manual/reference/error-codes.md (generated) and the manual's CI page where it shows a snippet.
- **Depends on / collides with, by its decider:** SRF-CIGRANT-1 changes the order of the validation of the same inline grants in internal/ci and may touch claims/check.go; SRF-CI-1 works in internal/ci/journal_replay.go. Not side by side with SRF-CIGRANT-1; the later landing rebases.
- **What a user or administrator notices:** A system mapping whose repositories template lets a claim alone name the project or the key is refused at the save. CI snippets show branch, environment and audience in quotes.
- **Shares files with** (not built side by side): SRF-CIGRANT-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-173** (holds as reported): A repositories template counts the slash between project and key as its anchor

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the anchor is judged within its part | anchorAt cuts the neighbouring literal at the '/' nearest to the substitution and asks for a character other than * and ? in what remains. Enforced at the save (422 template_unanchored). | Saving {{ x }}/npm-releases, web/{{ x }} or {{ a }}/{{ b }} is refused with the existing message; acme-{{ x }}/npm-releases and web/{{ x }}-releases stay possible. | It is the written rule; about five lines in a pure function. | Nothing; a mapping saved in the refused form is not converted, which the stage rule allows. |

  **Chosen:** Option A: anchorAt cuts the neighbouring literal at the '/' nearest to the substitution and asks for a character
  other than * and ? in what remains; enforced at the save with the existing 422 template_unanchored, whose message and sentence
  name the part. Package SRL-CI-1.

  **Why:** The code falls short of a rule the specification states with this very example; five lines in a pure function.

  **Checked in the code by the decider:** internal/ci/claims/template.go:349-369: anchorAt accepts any neighbouring literal
  piece holding a character other than * and ?, and '/' is one. check.go:322-331 then checks only the shape with the stand-in
  a0. docs/spec/ci-federation.md:1634-1638 states the rule per part and names '{{ … }}/npm-releases' as the case to refuse. No
  test of the anchor table has a '/'; no template of the unit or integration tests is of the refused form (view_test.go:102
  holds 'web/{{ project_path }}' as a view's selector, not through the validation). Pre-assessment right.

  **SR-175** (holds differently): The CI snippet writes a pinned branch, an environment and the audience into YAML without quoting

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: every stored value is written as a double-quoted YAML scalar | One helper (the JSON form of the string without HTML escaping, which is valid YAML) used for aud, environment, the branch in GitHub's list, Bitbucket's branch key and audience, and for GitLab's whole 'if' text. No value is refused; a line break appears as \n inside the quotes. | Snippets show quotes: branches: ["main"], environment: "production", aud: "https://…". Copying them works as before, and unusual branch names now work too. | One rule for every value and every CI system; it also repairs legal but unusual names; no new error to explain. | The snippet looks slightly less like the examples in the vendors' documentation; the expected texts of the tests change. |
  | B: A plus a refusal of control characters | Additionally 422 for the snippet, or for the save, when a pinned value or an audience holds a control character. | An administrator meets an error for a value no CI system produces. | A second line of defence. | With quoting nothing is left to defend; a snippet that cannot be shown helps nobody. |

  **Chosen:** Option A: one helper writes a stored value as a double-quoted YAML scalar (the JSON form of the string without
  HTML escaping), used for aud, environment, each branch of GitHub's list, Bitbucket's branch key and audience item, and
  GitLab's whole 'if' text. Example values are written the same way, so a snippet's form does not depend on what is pinned. No
  value is refused. Package SRL-CI-1.

  **Why:** Quoting at the one place where text becomes YAML closes the finding and repairs legal but unusual branch names. A
  refusal of control characters on top would defend nothing that quoting leaves open.

  **Checked in the code by the decider:** internal/ci/mappings_snippet_providers.go:223-234 writes the pinned branch raw into
  'branches: [..]', :244 the environment raw, :285-306 Bitbucket's branch key and audience raw; mappings_snippet.go:230 'aud:
  %s', :411 'environment: %s'; :312-320 GitLab's rule is '- if: $CI_COMMIT_BRANCH == "…"' as a plain YAML scalar, so ' #' cuts
  it and ': ' changes the structure: the pre-assessment's correction of the report is right. claims/condition.go:645
  checkLiteral bounds length and type only. Git allows ',', '#', quotes and brackets in a branch name, so this is also an
  ordinary defect. The snippet tests already parse each snippet as YAML (mappings_snippet_test.go).


### SRL-BAKENC-1: Backups are encrypted to post-quantum age keys; a classical X25519 key is no longer accepted.

- **Findings:** SR-161
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule: the client-side encryption of a backup's table files wraps to hybrid recipients (ML-KEM-768 with X25519, prefix age1pq1) and to no other type. Enforced in internal/backup/format/clientside.go: ParseRecipients uses age.ParseHybridRecipient, ParseIdentities age.ParseHybridIdentity.
  2. A classical line (age1… or AGE-SECRET-KEY-1…) is refused with a sentence that says the type is no longer taken and names 'age-keygen -pq' of age 1.3 or newer; a refused identity line is never repeated in the error.
  3. Decision: hybrid only, not both. The owner's policy asks for post-quantum schemes where they exist, the linked filippo.io/age v1.3.2 ships one, and a second type is a compatibility path the stage rule forbids. Recorded as a decision block under R-BAK-027 with the declined options; it stands until the owner objects.
  4. The chart: the pattern of backup.encryption.recipients in values.schema.json matches a hybrid recipient (length taken from a generated key), the comment and example in values.yaml change, restore.identity's comment names age-keygen -pq.
  5. The doc text of backup.encryption.recipients_file and of --identity-file (restore, verify) names the hybrid type.
  6. No new command: the key is made with age's own tool, as before.
- **Where:** internal/backup/format/clientside.go, internal/config/backup.go (doc text, then schema and reference), cmd/quader/backup_restore.go and backup_verify.go (flag texts), deploy/helm/quader/values.schema.json and values.yaml; fixtures in internal/backup/{format,create,restore,verify}/clientside_test.go, test/integration/backup/create_roundtrip_test.go, test/chart/backup_encryption_test.go and backup_verify_test.go.
- **Tests:** Unit, internal/backup/format: a generated hybrid identity, its recipient through ParseRecipients, 16 bytes encrypted and opened; an X25519 recipient line and an X25519 identity line are each refused with the sentence, the identity line not repeated. Milliseconds. The existing TestR_BAK_027 cases, the integration round trip and the two chart tests change their key and gain no case and no run time.
- **Gate:** Integration area backup; the chart tests (test/chart); the generators (configuration schema and reference, Helm values reference).
- **Docs:** docs/spec/backup-and-restore.md (R-BAK-027 with the decision block, H-48), docs/spec/ha-and-helm.md (R-HA-060 where it shows a recipient), docs/security/backup-and-restore.md, docs/manual/operate/protect-backups.md (age-keygen -pq, the needed age release, the new example), docs/manual/reference/configuration.md and helm-values.md (generated), docs/developer/backup.md.
- **Depends on / collides with, by its decider:** After SRL-BACKUP-1 (the same pages docs/security/backup-and-restore.md and docs/spec/backup-and-restore.md, the same integration area). Not side by side with SRF-BAK-2 for the same reason.
- **What a user or administrator notices:** Whoever sets backup recipients makes the key with age-keygen -pq (age 1.3 or newer) and enters a public key of about 2,000 characters. An X25519 recipient or identity is refused at start with a sentence that says what to do.
- **Shares files with** (not built side by side): SRL-BAKTABLE-1, SRF-BAK-2, SRL-STORE-1, SRL-TERMINAL-1, SRL-CHARTKEYS-1, SRL-ANALYSIS-1, SRL-SIGNKEY-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-161** (holds as reported): Backup encryption accepts only classical X25519 age recipients although the linked age release has a hybrid one

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: hybrid recipients only | ParseRecipients and ParseIdentities take the hybrid type alone; a classical age1… line is refused with a sentence that names age-keygen -pq. The chart's pattern, the examples, the manual and R-BAK-027 change with it. | An administrator who sets recipients makes the key with age-keygen -pq (age 1.3 or newer); the public key is about 2,000 characters instead of 62. A backup encrypted to an old X25519 key is not restorable with the new release. | One type, no choice to explain, the policy holds by construction, and it matches the signature. Pre-alpha: no compatibility is owed. | Distributions that still package age before 1.3 have no -pq, so the operator downloads a newer age; a long value in the Helm values. |
  | B: accept both, recommend hybrid | Each line is parsed as hybrid or classical; the library refuses a file that mixes them; the documentation recommends hybrid. | Existing X25519 keys keep working; an administrator can choose the weaker type without being told. | Works with every age release. | A compatibility path nobody needs before the first stable release, a second type in tests and documentation, and a mixing error to explain. |
  | C: document it as a gap | One H- entry on the backup page. | None. | No work. | The library is linked already, so nothing forces the deviation from the policy. |

  **Chosen:** Option A, hybrid only: ParseRecipients and ParseIdentities take the hybrid type alone; a classical age1… or
  AGE-SECRET-KEY-1… line is refused with a sentence that names age-keygen -pq (age 1.3 or newer), and a refused identity line is
  never repeated. The chart's pattern, values, examples, manual and R-BAK-027 change with it, with a decision block that stands
  until the owner objects. Package SRL-BAKENC-1.

  **Why:** The owner's stated policy asks for post-quantum schemes where they exist, the linked library ships one, and the
  signature of the same backup is post-quantum already. Accepting both types would be the compatibility path the stage rule
  forbids and would let an administrator pick the weaker type unknowingly.

  **Checked in the code by the decider:** internal/backup/format/clientside.go: ParseRecipients calls age.ParseX25519Recipient
  and ParseIdentities age.ParseX25519Identity, nothing else. go.mod:16 filippo.io/age v1.3.2; its pq.go has ParseHybridRecipient
  (prefix age1pq1), ParseHybridIdentity, GenerateHybridIdentity and calls the hybrid type 'the standard age public key', usable
  only with other post-quantum recipients; filippo.io/hpke is already in go.mod; its age-keygen has -pq. The chart refuses a
  hybrid key (values.schema.json:5656, pattern of 58 characters). Q-BAK-141 chose Ed25519 with ML-DSA-65 for the same backup
  because it is kept for years. The policy 'no RSA, post-quantum schemes where possible' stands in SECURITY_REPORT.md:579 as the
  owner's; rules.md and the decision indexes do not repeat it. Pre-assessment right. The manifest's recipients are shown by
  neither backup list (encryptionText prints the scheme) nor the UI, so the long key shows nowhere.


### SRL-BAKTABLE-1: A restore reads a backup's database file only up to the size its signed manifest names, and a create run no longer takes a pool object with a wrong checksum for a saved blob.

- **Findings:** SR-159, SR-165
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule: a table file of a backup is never decompressed beyond the size its manifest names. One helper in internal/backup opens every table file (the restore's load, readCanaries, ReadBackupKeys). Decision: one helper, not two copies, so the rule has one place; restore already imports internal/backup.
  2. The decoder is untrusted.NewZstdReaderWindow(plain, max(Bytes, 64 MiB), 64 MiB). Reason for the max: the module lowers the window bound to the memory bound and refuses a bound of 0, and an empty table has Bytes 0; the encoder writes windows of 4 to 8 MiB, so 64 MiB refuses no genuine file.
  3. The helper counts the decompressed bytes: it fails at the first byte beyond TableFile.Bytes and at the end when fewer came, with an error that names the file and both sizes. It also fails as soon as the stored bytes pass compressedBytes (an object swapped for a larger one after check 1). The SHA-256 comparison at the end stays.
  4. The two tables read into memory (secret_key_canary, storage_keys) are refused past 64 MiB decompressed whatever the manifest says; the row bound of storage_keys stays.
  5. Manifest.Validate refuses a table whose bytes or compressedBytes is negative.
  6. internal/archtest/decoders.go loses its two entries for the backup readers.
  7. Decision: no second pass that hashes a file before loading it (it would double the transfer of large tables). For an unsigned backup taken with --accept-unauthenticated the named size is the forger's; that is H-46 and is said there.
  8. SR-165: existing() of internal/backup/create/copy.go counts a plain pool object only when the store reports no SHA-256 or one equal to the blob's digest, the condition confirmPool has; otherwise the blob is copied. Decision: an object without a reported checksum still counts by its size, so an interrupted large backup keeps its progress on every store; H-558 says so.
- **Where:** internal/backup (new helper file, storagekeys.go), internal/backup/restore/source.go, internal/backup/format/manifest.go (Validate), internal/backup/create/copy.go (existing), internal/archtest/decoders.go; tests beside each.
- **Tests:** Unit, internal/backup: a manifest naming 10 bytes with a file of 1 MiB of zeros compressed (a few dozen stored bytes) fails with the size error after at most one buffer; an empty table and a table of the exact size load; a file one byte short fails at the end; a stored object longer than compressedBytes fails; ReadBackupKeys with the same inflated file fails. Under 50 ms together, data in bytes. Unit, internal/backup/create/run_test.go beside TestR_BAK_006_CheckExistingSkipsObjectsAPredecessorCopied: a pool object of the blob's size and other content whose in-memory target reports its SHA-256 is copied over, the pool then holds the blob's bytes; milliseconds. The existing archtest shows no unbounded decoder is left. No integration test added.
- **Gate:** Integration area backup (also restoreversions and vulnrestore if the gate's selection names them for internal/backup); the architecture tests.
- **Docs:** docs/security/backup-and-restore.md (What a restore trusts: the row on a changed table file says where the read stops), docs/spec/backup-and-restore.md (R-BAK-003 or R-BAK-020: a file is read up to the manifest's size; R-BAK-006 'Existing objects'; H-558: the existence check by size; H-46: the size of an unsigned backup is the forger's), docs/developer/backup.md, docs/spec/architecture.md where R-ARCH-028 lists the exceptions.
- **Depends on / collides with, by its decider:** SRF-BAK-2 (create/preflight.go, restore/restore.go) and SRF-PANIC-1 (backup/verify/verify.go, restore/blobs.go) work in the same tree and area in other files: not side by side with them, the later landing rebases the shared pages. SRF-IMG-1 removes its own line of internal/archtest/decoders.go: the later landing rebases.
- **What a user or administrator notices:** A restore, or a key check before it, stops at an inflated table file at once and names the file. Nothing changes for a genuine backup.
- **Shares files with** (not built side by side): SRF-BAK-2, SRF-PANIC-1, SRL-BAKENC-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-159** (holds differently): A restore decompresses table files from the backup target without a bound on the decompressed size

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a file is read only up to the size its manifest names | Both readers open the stream through untrusted.NewZstdReaderWindow with a window of 64 MiB. fileReader counts the decompressed bytes and fails as soon as they pass TableFile.Bytes, and at the end when they are fewer. The two tables held in memory (secret_key_canary, storage_keys) also get an absolute cap (for example 16 MiB). The decoder's own cap must be max(Bytes, 64 MiB), since an empty table has Bytes 0 and a small one a window above its content. | A restore or a verification of an inflated file stops at the first byte too many and names the file, instead of after the disk is full. | With a signed manifest the bound itself is authentic, so the flaw is closed there; it reuses the shared reader and ends two exceptions of the architecture check. | For an unsigned backup the claimed size is the attacker's; that is H-46. |
  | B: only the window and memory bound | The decoder options alone, as in bloblist.go. | The Job's memory is safe; the database's disk can still be filled. | Two lines. | Leaves the main effect open although the right number stands in the manifest. |
  | C: hash the whole file before loading it | Read each file twice: first hash and size, then load. | Every restore downloads each table file twice. | No foreign byte is ever decompressed. | Doubles the transfer of large tables and the restore time for a rare attack that option A already stops. |

  **Chosen:** Option A with one addition. Every reader of a table file reads it through one helper in internal/backup: the
  decoder is untrusted.NewZstdReaderWindow(plain, max(Bytes, 64 MiB), 64 MiB); the helper counts the decompressed bytes and
  fails at the first byte beyond TableFile.Bytes and at the end when fewer came; it also fails as soon as the stored bytes pass
  compressedBytes. The two tables held in memory (secret_key_canary, storage_keys) are refused past 64 MiB whatever the manifest
  says. Manifest.Validate refuses a negative bytes or compressedBytes of a table. The two entries of DecodersAllowed go. Package
  SRL-BACKUP-1.

  **Why:** The manifest already carries the exact decompressed size and is signed, so counting against it closes the finding at
  no cost to a genuine restore. Reading each file twice would double the transfer; decoder options alone would leave the
  database's disk open.

  **Checked in the code by the decider:** restore/source.go:52 zstd.NewReader(plain) without options; fileReader.Close compares
  stored size and SHA-256 only after the stream ended (:86-97); TableFile.Bytes (manifest.go:131, written by
  create/export.go:152 as the exact decompressed count) is compared nowhere; readCanaries fills a map without a bound;
  storagekeys.go:75 sets only the concurrency. checks.go:98-110 checkFiles asks for the stored size alone, so a swapped file of
  the same stored size is decompressed into the COPY before its hash fails, also under a valid signature: pre-assessment right
  on both differences. archtest/decoders.go:36-37 lists both files with '(SR-159)'; untrusted.NewZstdReaderWindow exists
  (untrusted/zstd.go:29), and internal/formats/untrusted is a leaf internal/backup may import. Checked in klauspost/compress
  v1.20.2: the decoder lowers its window bound to the memory bound (framedec.go:58) and refuses a memory bound of 0
  (decoder_options.go:93), and the encoder's windows are 4 to 8 MiB (encoder_options.go:249-258), so the pre-assessment's
  max(Bytes, 64 MiB) is needed and a 64 MiB window refuses no genuine file. Not in the pre-assessment: rawReader also keeps
  reading a stored object that is larger than compressedBytes.

  **SR-165** (holds as reported): The copy's existence check takes any pool object of the listed size for the blob

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: a reported different checksum is not the blob; the rest belongs to H-558 | existing() gets the condition confirmPool has: a plain object whose reported SHA-256 differs from the digest does not count, and the blob is copied. H-558 gains the sentence that an object found by the existence check whose store reports no SHA-256 is taken by its size, with verify --deep as the remedy. | No change for a genuine target. | One condition, the same rule before and after a copy; resuming a large backup keeps working on every store. | An attacker who uploads without a SHA-256 checksum still passes; that remains documented. |
  | B: only a matching reported checksum counts | existing() accepts a plain object only when o.SHA256 equals the digest; without a reported checksum the blob is copied again. | A first backup of terabytes that was interrupted starts the large blobs again (they carry a composite checksum), and on a store that reports none it starts everything again; with Object Lock each re-copy adds a locked version. | Closes the case fully on a store that refuses overwrites. | Costs every interrupted large backup its progress, against an attacker who on an ordinary store can overwrite the object a minute later anyway. |
  | C: turn 'auto' on only for this installation's own unfinished run | The switch is derived from the run table instead of the target's directories. | After a restore, where the run table is empty, a first interrupted run is not resumed. | A stranger's directory no longer switches the check on. | The specification decided the opposite with a reason (R-BAK-006: read from the target, since backup_run is empty after a restore), and 'always' stays open. |

  **Chosen:** Option A: existing() gets confirmPool's condition: a plain object whose store reports a SHA-256 other than the
  blob's digest does not count, and the blob is copied. H-558 gains the sentence that an object found by the existence check
  whose store reports no SHA-256 is taken by its size, with quader backup verify --deep as the remedy. Rides in package
  SRL-BACKUP-1.

  **Why:** One condition, the same rule before and after a copy. The strict rule (only a matching reported checksum counts)
  would make every interrupted large backup start its multipart blobs again, against an attacker who can overwrite the object
  afterwards anyway.

  **Checked in the code by the decider:** internal/backup/create/copy.go:313-336 existing() accepts a plain object by o.Size ==
  want alone; confirmPool (:474) refuses a reported SHA-256 that differs after a copy of its own. target/store.go:49-51: SHA256
  is filled only where the store reports a full-object checksum. H-558 already documents that whoever may write the pool can
  alter an object in place. Pre-assessment right; an attacker who uploads without a checksum still passes, which only H-558's
  ground covers.


### SRL-IMPORT-1: The import of NuGet packages and Ansible collections publishes an archive only when it is the package and version the source listed.

- **Findings:** SR-163
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule (R-IMP-004, now for all three formats): the importer sends an archive only when the identity the archive itself states equals the listed name and version. Enforced in Publish of each format, before any request to the target.
  2. NuGet (internal/importer/nuget.go): nupkg.Inspect on the spool file with the format's default limits; the id is compared without regard to case, the version with version.Parse and Equal (1.0 equals 1.0.0, build metadata ignored).
  3. Ansible (internal/importer/ansible.go): collection.ReadArchive with collection.DefaultLimits(); namespace, name and version are compared exactly.
  4. A difference fails the item with identity_mismatch and both identities in the detail; an archive whose identity the reader cannot give fails with identity_mismatch and the reader's sentence, as npm does. No request leaves.
  5. Decision: the format's own leaf readers, not a small reader in the importer: the target reads the identity with the same code, so the two cannot disagree. The cost is one more read of each archive on the operator's machine.
  6. By the equality the Ansible version written into the part's Content-Disposition is one the reader's grammar accepted; this closes SR-291 (Info), which the landing marks too.
- **Where:** internal/importer/nuget.go (Publish), internal/importer/ansible.go (Publish), internal/importer/importer_test.go or a test file per format.
- **Tests:** Unit, internal/importer: a .nupkg and a collection tarball of a few hundred bytes each whose identity differs from the plan give identity_mismatch and the target stub counts no request; a .nupkg whose nuspec says 1.0 against a listed 1.0.0 and an id in other case is sent; a file that is no archive gives identity_mismatch. Milliseconds. No integration test added.
- **Gate:** Integration area importer; the architecture tests (the importer's new imports of two leaf packages).
- **Docs:** docs/spec/import.md (R-IMP-004: the identity rule for every format), docs/security/import.md (the bullet 'Identity', and that naming the packages narrows H-831 for all three formats), docs/manual/administer/import.md (the row of identity_mismatch), docs/developer/import.md.
- **Depends on / collides with, by its decider:** No file in common. SRF-ZIP-1 makes nupkg's reader stricter; the importer inherits it in either order.
- **What a user or administrator notices:** The import report shows such a version as failed with identity_mismatch and both names; genuine packages import as before.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-163** (holds as reported): The NuGet and Ansible importers publish an archive without comparing its own name and version with the listing

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the importer reads the archive's identity with the format's own reader before it sends anything | NuGet.Publish calls nupkg.Inspect on the spool file and compares the id without regard to case and the version in NuGet's normalised form (1.0 equals 1.0.0, build metadata ignored). Ansible.Publish calls collection.ReadArchive and compares namespace, name and version. A difference, or an archive without a readable identity, fails the item with identity_mismatch and no request leaves. The Ansible version is checked against the version grammar before it is written into the part header, which also closes SR-291. | The report shows such a version as failed with identity_mismatch and both names; genuine packages import as before. | The same rule as npm, with the same reader the target uses, so the two cannot disagree. | Each archive is opened once more on the operator's machine. |
  | B: compare after the publish | After the publish the importer reads the target's listing and reports a difference. | The report is right, but the foreign package is already stored. | No archive reader in the importer. | Detects instead of prevents; a NuGet version cannot simply be taken back. |

  **Chosen:** Option A: NuGet.Publish calls nupkg.Inspect on the spool file and compares the id without regard to case and the
  version with version.Equal; Ansible.Publish calls collection.ReadArchive and compares namespace, name and version exactly. A
  difference, or an archive whose identity the reader cannot give, fails the item with identity_mismatch (the reader's sentence
  or both identities as the detail) and no request leaves. The equality also means the Ansible version in the part header is one
  the reader's grammar accepted, which closes SR-291. Package SRL-IMPORT-1.

  **Why:** It is the rule R-IMP-004 has for npm, read with the reader the target itself uses, so the two cannot disagree.
  Comparing after the publish would only detect what is already stored.

  **Checked in the code by the decider:** internal/importer/nuget.go:390 Publish ignores plan and version (both '_') and sends
  the bytes; ansible.go:427-448 uses p.Name and v.Version only for the part's file name; npm.go:343-349 has the check
  (CodeIdentityMismatch, also used for an unreadable archive). The target takes the identity from the archive with the readers
  named: formats/nuget/publish.go:62 nupkg.Inspect, and formats/ansible/publish.go:65 Inspect, which calls
  collection.ReadArchive (inspect.go:42). Both readers are leaf packages (archtest/layers.go:138,185) a domain package may
  import; the importer imports no format package today. nuget/version has Parse and Equal. Pre-assessment right.


### SRL-LOG-1: The request log and the log copy of the audit trail are written whatever log level is set.

- **Findings:** SR-157
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule: a record of the streams audit and request is written at INFO whatever log.level, log.levels or a temporary override says. Enforced in compHandler.Enabled (internal/observability/logger.go): for h.stream == StreamAudit or StreamRequest it answers lvl >= INFO. It holds for the Bastion's request log as well, which uses the same middleware.
  2. log.request.enabled stays the only switch of the request log; the audit copy has none (R-OPS-015 promises it).
  3. Decision: the upstream stream is not touched. Its levels are deliberate (DEBUG for a quiet probe, WARN for a refused egress), and its switch log.upstream.enabled is read by no code, so pinning it would leave no way to quiet it. That dead key is reported, not fixed here.
  4. Decision: no refusal of log.level warn or error, no start-up warning: the level keeps its meaning for app messages.
  5. The doc text of log.level says what it governs (app and upstream records) and what it does not.
- **Where:** internal/observability/logger.go (compHandler.Enabled and its comment), internal/config/log.go (doc text of level, then the generated schema and reference), internal/observability/logger_test.go.
- **Tests:** Unit, internal/observability/logger_test.go, one test with a buffer: NewLogging with Level error; Stream(StreamAudit).Info writes one line; a request through the RequestLog middleware writes one line, also under an override of http to error; Component("http").Info on the app stream writes none. Bytes of data, under 5 ms. No integration test added; no CI leg gains a measurable second.
- **Gate:** Integration areas server and audit; the generators (configuration schema and reference).
- **Docs:** docs/spec/operations-and-observability.md (R-OPS-010, R-OPS-012, R-OPS-015: which streams follow the level), docs/security/audit.md (the paragraph on the log copy), docs/security/data-and-secret-flow.md (the paragraph on overrides: an override cannot silence the request log or the audit copy), docs/developer/observability.md, docs/manual/operate/monitor.md or configuration.md where log.level is explained, docs/manual/reference/configuration.md (generated).
- **Depends on / collides with, by its decider:** None. No package of the plan touches internal/observability/logger.go.
- **What a user or administrator notices:** With log.level warn or error Quader still writes one line per request and per audit event. To have no request log, set log.request.enabled: false.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-157** (holds as reported): The audit log copy and the request log are INFO records that log.level warn or error silences

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the level governs the app stream; audit and request do not follow it | compHandler.Enabled answers lvl >= INFO for the streams audit and request, whatever log.level, log.levels or an override says. log.request.enabled alone switches the request log off. The rule sits in one function and holds for every caller. | With log.level: warn an operator still gets one line per request and per audit event. Whoever wants no access log sets the existing key log.request.enabled: false. An override of http still changes the component's own app messages. | It is what R-OPS-015 and audit.md already promise; no new setting; it also closes the override road; it matches what people know from web servers (error level and access log are separate). | An operator who used warn to get rid of the request log must set a second key. |
  | B: only the audit stream is exempt | The same line for StreamAudit only; the request log keeps following the level of http. Both facts are written into R-OPS-010 and R-OPS-012. | The audit copy is always there; log.level: warn still removes the access log. | Smallest change of what is logged; warn keeps meaning few lines. | Two switches for one stream, one of them hidden; an override can still silence the request log, which is half of the finding. |
  | C: refuse log.level above info | The configuration validation no longer accepts warn and error. | The process does not start with log.level: warn. | Nothing can be silenced by accident. | Takes away a level operators use for app messages; does not close the override. |

  **Chosen:** Option A, limited to the two streams the finding names: compHandler.Enabled answers lvl >= INFO for the streams
  audit and request, whatever log.level, log.levels or an override says. log.request.enabled stays the only switch of the
  request log; the audit copy has none. The upstream stream is left as it is. Package SRL-LOG-1.

  **Why:** One condition in one function makes the code do what R-OPS-010 and R-OPS-015 already promise, and closes the override
  road as well. Refusing warn and error would take away a level operators use for app messages.

  **Checked in the code by the decider:** Read internal/observability/logger.go: Stream() gives every stream the variable l.def
  (:113), compHandler.Enabled compares the level only (:449-451), WithAttrs sets c.stream from the attribute "log" and switches
  to the component's level (:485-490). requestlog.go:116 builds log=request, component=http and writes at INFO (:239);
  audit/logcopy.go writes at INFO; async.go drop() relies on that copy. config/log.go allows warn and error. R-OPS-010 and
  R-OPS-015 say MUST. No test asserts the silencing. Pre-assessment right. Beyond it: the upstream stream follows the level too,
  by design (roundtripper.go:181-187 writes DEBUG for a quiet probe, WARN for a refused egress, Q-OPS-492), and its switch
  log.upstream.enabled (config/log.go:27) is read by no code (git grep finds it only in the generated reference), so a rule that
  also pinned the upstream stream would leave no way to turn it off.


### SRL-TERMINAL-1: The command line shows control characters and line breaks in foreign names as visible text instead of sending them to the terminal, and a backup manifest may name only the table files a backup writes

- **Findings:** SR-160, SR-244
- **Size:** M (up to a day)
- **Wave:** 3
- **What is built (the part `backup-ci/SRL-CLI-1`):**
  1. Rule: no admin or backup command, and no final error line of any command, writes a control character other than newline and tab to its standard output or standard error. Enforced once, in run() of cmd/quader/main.go: the streams handed to adminCmd and backupCmd are wrapped, and the line 'quader: <error>' is printed through the same writer.
  2. The writer (a small file of its own in cmd/quader) passes all other text unchanged, including non-ASCII letters, and replaces: C0 controls except newline and tab, DEL, the C1 controls U+0080 to U+009F, the bidirectional controls U+202A to U+202E and U+2066 to U+2069, each by \uXXXX; a byte that is no valid UTF-8 by \xNN. It carries an incomplete multi-byte character to the next write; run() flushes it when the command returns.
  3. Decision: the boundary writer, not a quoting helper at each print: about ten call sites today, errors that wrap foreign text, and every later print are covered without anyone remembering. The \u form is valid inside a JSON string, so --json output keeps its value.
  4. Decision: serve and migrate keep the raw streams (the server's log is JSON and escapes by itself). Checked: no admin or backup command writes binary data, a carriage return or an escape sequence of its own.
  5. No grammar check of versions in the importers; the report prints what the source said, made visible.
- **Where (the part `backup-ci/SRL-CLI-1`):** cmd/quader/main.go (run), cmd/quader/safewriter.go (new, the name is the builder's), tests beside them.
- **Tests (the part `backup-ci/SRL-CLI-1`):** Unit, cmd/quader: the writer with ESC, DEL, U+009B split over two writes, U+202E, a lone byte 0x9b, newline, tab and 'ü'; writeReport with a version holding byte 0x1b leaves no byte below 0x20 except newline and tab; a JSON document holding U+009B decodes to the same value after the writer; run() with an error whose text holds ESC. Bytes of data, microseconds.
- **Gate (the part `backup-ci/SRL-CLI-1`):** Integration areas cmd, importer and backup.
- **Docs (the part `backup-ci/SRL-CLI-1`):** docs/developer/command-line.md (the rule and where it is enforced), one sentence each in docs/security/import.md and docs/security/backup-and-restore.md (what a source registry or an unsigned target can make a command print).
- **Depends on / collides with, by its decider (the part `backup-ci/SRL-CLI-1`):** None in files. SRF-BAK-2 changes what restore writes (internal/backup/restore, cmd/quader/backup_restore.go), not main.go; either order.
- **What a user or administrator notices (the part `backup-ci/SRL-CLI-1`):** A name, version or note from a source registry or from a backup's manifest that holds control characters is printed as visible text such as \u001b[2K.
- **What is built (the part `sweeps-bounds/SRL-CLI-1`):**
  1. Rule: a text that did not originate in Quader (an object's or file's name, a manifest's field, a detail built from them) is written to a command's plain output only through one function. New leaf package `internal/termtext`: the text unchanged when it is valid UTF-8 and every character is printable (`unicode.IsPrint`), otherwise `strconv.Quote` of it. So C0, DEL, C1, bidi controls and a line feed cannot reach the terminal, and ordinary names look as today.
  2. Used in `cmd/quader/backup_verify.go` (a finding's object and detail) and `cmd/quader/admin_storage_offline.go` (`writeResult`: name and detail; the `pulled` line). The `--json` output is not changed.
  3. `Manifest.Validate` holds a table's name to `^[a-z][a-z0-9_]{0,62}$` (the builder checks it against the exported tables), its file to exactly `db/<name>.copy.zst`, and `blobs.file` to `blobs.idx.zst`. A manifest with another file name is not valid; verify and restore therefore never join a foreign path into a key.
  4. The importer's progress line is not changed: a name reaches it only after `ValidName`.
  5. `docs/developer/command-line.md` gets the rule in one sentence, so that a new command uses the function.
  - Decisions: quote at the print site, not a filter over the whole output (a line feed in a name would still forge a line); equality with the written file name instead of the report's pattern, which would refuse `db/...`.
- **Where (the part `sweeps-bounds/SRL-CLI-1`):** new `internal/termtext`; `cmd/quader/backup_verify.go`, `cmd/quader/admin_storage_offline.go`; `internal/backup/format/manifest.go` (`Validate`).
- **Tests (the part `sweeps-bounds/SRL-CLI-1`):** Unit only, bytes, microseconds. `internal/termtext`: a table (plain text, umlauts, byte 0x1b, a line feed, U+009B, U+202E, invalid UTF-8). `cmd/quader`: `writeResult` and the verify printer with a name that holds 0x1b and a line feed write exactly one line with no control character. `internal/backup/format`: `DecodeManifest` refuses a table file of another name, a path with `..`, and another `blobs.file`; the manifest the create run writes passes (the existing fixture writes real names). No integration test added.
- **Gate (the part `sweeps-bounds/SRL-CLI-1`):** conventions, backup, cmd, storageverify
- **Docs (the part `sweeps-bounds/SRL-CLI-1`):** `docs/spec/backup-and-restore.md` R-BAK-003 (a table's file and the blob list carry the names the backup writes); `docs/developer/command-line.md` (foreign text goes through `termtext`); `docs/developer/backup.md` where it describes `Validate`.
- **Depends on / collides with, by its decider (the part `sweeps-bounds/SRL-CLI-1`):** Not side by side with SRF-BAK-2, which changes the output of the same backup commands (`cmd/quader` restore and backup files, `internal/backup/create`): the later landing rebases. SR-160 (Low, another group) is the same function at `cmd/quader/backup_list.go`, `cmd/quader/admin_import.go` and `internal/backup/restore/checks.go`: if it is fixed, it belongs in this package or directly after it.
- **What a user or administrator notices (the part `sweeps-bounds/SRL-CLI-1`):** A name with control characters appears quoted in `quader backup verify` and `quader admin storage offline`; a manifest with an invented table file name is reported as not valid.
- **Lands after:** SRL-BAKTABLE-1
- **Shares files with** (not built side by side): SRF-BAK-2, SRL-BAKENC-1
- **Settled across the groups (this holds where it differs from the points above):** The parts chose opposite places and each named the other's weakness, so both are built, each for what the other leaves open. (1) backup-ci's boundary writer holds for control characters: run() of cmd/quader/main.go wraps the streams handed to adminCmd and backupCmd and prints the final 'quader: <error>' line through the same writer; it covers every print and every wrapped error without anyone remembering; serve and migrate keep the raw streams. (2) sweeps-bounds' quoting holds for a foreign name in plain output, because the writer must let a line feed pass and a name with one would forge a line: internal/termtext (unchanged when valid UTF-8 and printable, else strconv.Quote) at the print sites both parts name: cmd/quader/backup_verify.go (a finding's object and detail), admin_storage_offline.go (name, detail, the `pulled` line), and backup-ci's sites backup_list.go, admin_import.go and the messages of internal/backup/restore/checks.go. A quoted text holds nothing the writer replaces, so nothing is escaped twice; --json output goes past termtext and through the writer only, whose \u form is valid inside a JSON string. (3) docs/developer/command-line.md says both: the writer is the net, the function is the rule for a new print of foreign text. (4) The manifest rule of sweeps-bounds (table name pattern, file exactly db/<name>.copy.zst, blobs.file) stays here; it lands after SRL-BAKTABLE-1, which adds the negative-size check to the same loop of Manifest.Validate (internal/backup/format/manifest.go:226). Gate: cmd, importer, backup, storageverify, conventions.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-160** (holds as reported): CLI reports print strings of a source registry and of backup manifests to the terminal with control characters

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one writer in front of the commands' standard streams | run() in cmd/quader/main.go wraps stdout and stderr for admin and backup, and for its own final error line, in a writer that replaces every control character except newline and tab (below 0x20, 0x7f, 0x80 to 0x9f) and the bidirectional controls by its \u escape. serve and migrate keep the raw streams. The \u form stays valid inside a JSON string, so --json output keeps its meaning. | A foreign string with control characters is shown as visible text such as \u001b[2K. Ordinary output is unchanged. | One place, closed for every present and future command and for error texts; no call site can forget it. No admin or backup command writes binary data to stdout (storage offline get writes to a file and prints one line). | The writer must carry a multi-byte character split over two writes; a command that later writes binary output needs the raw stream. |
  | B: a quoting helper at each call site | The report's proposal: a helper for foreign strings used in writeReport, backup list and the restore checks, plus a check of the version grammar in the importers. | The same for the named places. | The reader of the code sees which value is foreign. | About ten call sites today, every new line can miss it, and errors that wrap foreign text stay open. |

  **Chosen:** Option A: run() of cmd/quader/main.go hands admin and backup a streams value whose stdout and stderr go through
  one writer, and prints its own final error line through it for every command. The writer passes newline, tab and all other
  text unchanged and replaces C0 controls, DEL, C1 controls (U+0080 to U+009F), the bidirectional controls (U+202A to U+202E,
  U+2066 to U+2069) by \uXXXX and a byte that is no valid UTF-8 by \xNN; it carries an incomplete multi-byte character to the
  next write and run() flushes it. serve and migrate keep the raw streams. No grammar check in the importers. Package SRL-CLI-1.

  **Why:** The rule 'no admin or backup command writes a control character to a terminal' is enforced once at the boundary, for
  every present and future print and for error texts that wrap foreign strings. Quoting at each call site leaves about ten
  places today and every new one to forget.

  **Checked in the code by the decider:** cmd/quader/admin_import.go:203-213 prints Name, Version, Detail, Error, NotKept, Notes
  with %s; backup_list.go:71-83 prints the Refused text, QuaderVersion, KeyIDs, Incarnation with %s; main.go:76 prints the final
  error with %v. Checked what admin and backup write to standard output: text or JSON only (admin_storage_keys.go:184
  json.Encoder; storage offline get writes its file and prints one line, admin_storage_offline.go:228); the commands' loggers
  write JSON to s.stderr, which escapes control characters itself; no command writes a carriage return or an escape sequence,
  and nothing type-asserts the streams (they are io.Writer, main.go:19-23). Go's JSON encoder leaves DEL, C1 and bidirectional
  controls raw, so --json output needs the writer too. Pre-assessment right.

  **SR-244** (holds differently): backup verify, the offline storage tool and the import's progress print foreign names to the terminal

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one function for foreign text, and the manifest's own rule | A small shared function returns a text as it is when every character is printable, and quoted (`strconv.Quote`) otherwise. It is used wherever a command prints a name or detail that came from a bucket, a directory, a manifest or a source registry: the two sites here and those of SR-160. `Manifest.Validate` also holds a table's file to the name the backup gives it (`db/<name>.copy.zst`) and its name to a table's grammar. | Ordinary names look as today. An object with control characters appears quoted, so its real name can be read. A manifest with an invented file name is refused as not valid. | Closes both findings with one rule, keeps output for scripts unchanged in the normal case, and a line feed in a name cannot forge a line. | Each new command has to remember the function; a short sentence in the developer page on the command line covers it. |
  | B: filter the command's whole output | The writer behind `s.stdout` replaces control characters except line feed and tab. | The same, without quotes. | No site can be forgotten. | A line feed inside a name still forges a line, which is the main effect. Progress output that uses terminal codes would break. |

  **Chosen:** Package SRL-CLI-1. (1) One leaf function, `internal/termtext`, returns a text unchanged when it is valid UTF-8 of
  printable characters, and quoted with `strconv.Quote` otherwise; a command's plain output passes every name or detail that
  came from a bucket, a directory, a manifest or a source registry through it: `backup verify` (object, detail) and the offline
  storage tool (name, detail). (2) `Manifest.Validate` holds a table's name to a table's grammar, its file to exactly
  `db/<name>.copy.zst`, and `blobs.file` to `blobs.idx.zst`. The importer's progress line is not changed.

  **Why:** One rule at the print site covers every source of a foreign name, keeps ordinary output unchanged for scripts, and a
  line feed in a name cannot forge a line (a filter on the whole output could not stop that). Equality with the written name is
  simpler and stricter than a pattern.

  **Checked in the code by the decider:** Read `cmd/quader/backup_verify.go` 84-88: `f.Kind + " " + f.Object` and, for an
  unauthenticated backup, `f.Detail`, printed as they are; `internal/backup/verify/verify.go` 496: the object is `Layout.Dir(id)
  + t.File`; `internal/backup/format/manifest.go` 246: a table's file is held to not empty only.
  `cmd/quader/admin_storage_offline.go` 326 `writeResult` prints `r.Name` and `r.Detail`; `internal/blob/offline/read.go` 117
  reports a name outside the layout with that name. Third site: `internal/importer/runner.go` 252 returns for a name that fails
  `ValidName` before `progress` is called, so the progress line does not hold; the name reaches the final report, which is
  SR-160's site. The backup writes `db/<table>.copy.zst` (`create/export.go` 151, `format/layout.go`) and `blobs.idx.zst`
  (`create/finalize.go` 320), so the report's pattern 'no slash' would refuse every real backup. The pre-assessment is right on
  all four points. I add: `t.File` is also joined into the key that verify and restore read, so holding it to the written name
  closes a read of another object as well.


## Not fixed by a change of its own

### SR-158: ride

**Landed:** 2026-12-25, with SRF-BAK-2 (Q-BAK-1971); the report's row names the change.

A restore sends requests signed with its blob-store or journal credential to the endpoint the manifest names (holds
differently).

**Chosen:** SRF-BAK-2 (queued, it reworks the restore's output). It adds: the warning of a restore with --accept-unauthenticated
names, before check 8 contacts anything, each store the journal is read from (connection, endpoint or 'the configured endpoint',
bucket, prefix; sourceJournals of checks.go gains the endpoint), in the JSON report as well; H-46 gains the clause that the
forger also names the store the restore asks with its journal credential. One unit test in
internal/backup/restore/signature_test.go: the accepted unsigned restore's output names endpoint and bucket, a verified one
prints no such line (in-memory target, milliseconds). At its landing the report marks SR-158 as SR-162 and SR-164 are marked.

**Why:** The signature of SR-002 is the fix and has landed; what is left needs --accept-unauthenticated, which already hands the
forger the users and tokens. A line in the warning lets the operator see afterwards that a foreign host got the access key ID.

**Checked in the code by the decider:** cmd/quader/backup_restore.go:232-258 still copies bucket, prefix and endpoint of the
manifest's source connections onto the restoring configuration's client; journal/replay/open.go builds one client per entry, and
the credentials file carries no endpoint. restore/checks.go:45-66 loadManifest opens the manifest only through
listing.Manifests.Open with RequireVerified unless --accept-unauthenticated; docs/security/backup-and-restore.md:460 documents
the remaining row. Journal entries are authenticated by the key ring, so a foreign store can hide revocations and inject none.
warnUnauthenticated (restore.go:592) writes plain text to the restore's standard output, which is what SRF-BAK-2 reworks.
Pre-assessment right. A refusal of an unknown endpoint would stop a real recovery: the same cloud credential legitimately
reaches another region's endpoint.

## Notes

The decider: Read only; nothing was built, run or written. All eleven findings hold (eight as reported, three differently); none
is dropped and none needs the owner. Ten are fixed in seven packages, SR-158 rides with the queued SRF-BAK-2. Where the
pre-assessment was corrected: - SR-176: its bound 'for one answer' does not match its own mechanism. The counter is the turn's
(loop.go:320), so the bound is per turn; set to 64 MiB. The numbers 64 MiB, 1 MiB and 32 tool calls are estimates, not
measurements. - SR-157: the fix is kept to the audit and request streams on purpose (see the dead key below). - SR-159: added
that the stored bytes are bounded while read, and verified in the Zstandard module why the decoder's cap must be max(Bytes, 64
MiB). Everything else in it I found as written. Seen and not changed, for the orchestrator: - log.upstream.enabled
(internal/config/log.go:27, listed in docs/manual/reference/configuration.md) is read by no code: the upstream log cannot be
switched off by its key, only by the level. Not a finding of this group; it wants a small follow-up (wire it in
internal/app/wire_keys.go, or remove the key). - SR-291 (Info, the Ansible version in the multipart header) is closed by
SRL-IMPORT-1 and should be marked with it. - SR-175: a branch name that holds a double quote cannot be written inside GitLab's
rule expression at all; the YAML is correct after the fix, the rule would not match. Left as it is. SR-161 is decided as hybrid
only on the policy sentence the report quotes as the owner's (SECURITY_REPORT.md:579) and the stage rule; the policy stands in
no rules or decisions page, so the package records a decision block that stands until he objects. The one cost to an
administrator: age 1.3 or newer is needed to make the key, and older distributions package an earlier age. Order: SRL-BAKENC-1
after SRL-BACKUP-1; the three backup packages (SRL-BACKUP-1, SRL-BAKENC-1, SRF-BAK-2) not side by side, since they share two
pages and the integration area backup. SRL-LOG-1, SRL-CLI-1, SRL-IMPORT-1, SRL-CI-1 and SRL-AGENT-1 are independent of each
other. No package adds an integration or end-to-end test; every new test is a unit test of milliseconds, so no CI leg gains a
measurable second. Not checked: whether an edge in front of the docs search buffers request bodies (SR-174; the fix does not
depend on it), which stores report a full-object SHA-256 after a server-side copy (SR-165), and the pods' memory limits
(SR-176).

The first reader: Read only; nothing was built or run. Effect of SR-002 (768a57020e, landed today) on this group: it closes
SR-158 where a signing key is trusted, and its page already documents the rest. It does not close SR-159: a single table file
replaced by one of the same stored size is decompressed before its hash is compared, also under a valid signature. It does not
close SR-165 either. None of the eleven findings needs the owner: SR-161 follows from the crypto policy quoted in
SECURITY_REPORT.md and from the stage rule. A decider who wants X25519 keys to keep working would take its option B. Not
checked: whether the edge in front of the docs search buffers request bodies (SR-174), which stores report a full-object SHA-256
after a server-side copy (SR-165), and the pods' memory limits (SR-176). The bounds proposed for SR-176 (32 MiB, 1 MiB, 32 tool
calls) are estimates, not measurements.
