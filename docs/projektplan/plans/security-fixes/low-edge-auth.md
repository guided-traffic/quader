# Security fixes · Low findings · group `edge-auth`

One group of [the plan of the security review's fixes](../security-fixes-plan.md#the-low-findings): Low findings no package of
the Medium findings took, as two agents read them in the code on 2026-12-23 at main `49a4e7d59a`. The first assessed each
finding and wrote its options; the second checked the facts again and decided. Read only: nothing was built, run or measured. A
third reading settled names, merges and order across the groups; what it changed stands in a package's "Settled across the
groups" and holds where it differs.

The texts of the decisions below name a package as its decider did. Where the reading across the groups renamed or merged it,
the final name is:

| The decider's name | The package |
|---|---|
| SRL-CLAIMS-1 | SRL-OIDCEMAIL-1 |
| SRL-GROUPS-1 | SRL-GROUPGUARD-1 |
| SRL-POLICY-1 | SRL-CRYPTODOC-1 |

## Verdicts

| Finding | What it is | Reading | Verdict | Where it goes |
|---|---|---|---|---|
| SR-063 | The scan walk of a JPEG avatar stops at a byte the decoder skips, so the scan and visit bounds do not hold | holds differently | fix | SRL-AVATAR-1 |
| SR-064 | The listeners accept RSA certificates and offer RSA-authenticated TLS 1.2 suites, and TLS 1.2 is the default | holds as reported | document | documented, no code (written by SRL-CRYPTODOC-1) |
| SR-065 | The connect start changes state on a GET and refuses only two values of Sec-Fetch-Site | holds as reported | fix | SRL-CONNECT-1 |
| SR-066 | The failed-credential throttle counts an IPv6 client per address, not per /64 | holds as reported | fix | SRL-THROTTLE-1 |
| SR-067 | `email_verified` is read from the fixed claim while the address comes from the configurable e-mail claim | holds as reported | fix | SRL-OIDCEMAIL-1 |
| SR-068 | An approved command-line login still mints its token after the approver's sessions ended and tokens were revoked | holds as reported | fix | SRL-CLILOGIN-1 |
| SR-069 | RSA (RS256) is accepted for the local administrator's security key | holds as reported | document | documented, no code (written by SRL-CRYPTODOC-1) |
| SR-070 | A group that marks its members external takes a role holder without roles:write | holds as reported | fix | SRL-GROUPGUARD-1 |

## Packages

### SRL-AVATAR-1: A crafted JPEG avatar can no longer hide its scans from the check that bounds decoding time and memory

- **Findings:** SR-063
- **Size:** S (half a day)
- **Wave:** 1
- **Landed:** 2026-12-23, as decided (Q-UI-2613). Two points differ from the text below. Point 1 was not true for a second frame
  header: it replaced the first one's shape in the estimate (H-4895), and the decided rule, a second frame header is refused in
  the walk, landed the same day with the pictures of projects and repositories
  ([Q-API-626](../../../spec/api-and-ui.md#q-api-626--a-jpeg-with-a-second-frame-header-is-refused-before-a-slot-is-taken)).
  Test 1 does not show the finding, because a zero byte before a second scan still belongs to the first scan's data; the tests
  put the byte before the first scan and after a segment between two scans.
- **What is built:**
  1. Rule: the marker walk of an uploaded JPEG counts every frame header and scan the decoder will read. Enforced in walkJPEG, before a decoding slot is taken.
  2. A byte that is not 0xFF where a marker is expected is stepped over (`off++; continue`), as image/jpeg skips extraneous bytes. Decision: follow the decoder, do not refuse, because real files carry such bytes and the decoder accepts them on purpose.
  3. Nothing else of the walk changes: 0xFF fill bytes, 0xFF00, restart markers and 0xD8 are handled as today (they agree with the decoder or count more); EOI and a truncated segment end the walk as today (the decoder ends there too).
  4. The comment of walkJPEG says which decoder behaviour it follows, so a toolchain change that alters it is found by the test of point 3 below.
- **Where:** internal/avatar/process.go (walkJPEG and its comment); internal/avatar/bounds_test.go
- **Tests:** Unit, internal/avatar/bounds_test.go, on the existing jpegFrame helper, a few KB, milliseconds each: (1) one zero byte before the second scan and MaxScans+1 scans gives ErrComplex; (2) one zero byte before the frame header: components and progressive are still read, and Process refuses 2048 x 2048 progressive with four components by its cost; (3) a small real JPEG with a stray byte between two segments still decodes to a picture, which pins the decoder's behaviour the walk follows. No integration test; CI legs gain nothing measurable.
- **Gate:** conventions, api
- **Docs:** docs/spec/api-and-ui.md Q-UI-174 (one sentence: bytes between segments are stepped over as the decoder does). docs/security/user-avatars.md H-560 and H-640 are true again without a change; the builder reads them once against the code.
- **Depends on / collides with, by its decider:** None of the existing plan; no package touches internal/avatar.
- **What a user or administrator notices:** None for a real picture; a crafted one gets the existing 422.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-063** (holds differently): The scan walk of a JPEG avatar stops at a byte the decoder skips, so the scan and visit bounds do not hold

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the walk follows the decoder | In walkJPEG, a byte that is not 0xFF where a marker is expected is stepped over (`off++; continue`), as image/jpeg does, so every later segment is counted. 0xD8 after the start ends the walk, because the decoder refuses it. The bounds are enforced where they are today, before a slot is taken. | A picture with stray bytes between segments is still accepted. A crafted one gets the existing 422 too_complex or the dimensions refusal. | One line. It refuses no picture the decoder accepts: the decoder's own comment says real files carry such bytes and libjpeg only warns. The CPU and memory bounds are true again. | The walk depends on how Go's decoder behaves; the test pins it. |
  | B: refuse a stray byte | walkJPEG returns ErrCorrupt at such a byte. | A real photo with extraneous bytes, which works today, is refused as corrupt. | Stricter, and also one line. | Refuses what real encoders and cameras write, for no extra safety over A. |

  **Chosen:** Option A, in SRL-AVATAR-1. In walkJPEG a byte that is not 0xFF where a marker is expected is stepped over (`off++;
  continue`), as image/jpeg does, so every later frame header and scan is counted. Nothing else of the walk changes (0xD8 keeps
  being stepped over). The bounds stay where they are, before a decoding slot is taken. No picture the decoder accepts is
  refused.

  **Why:** One line closes the CPU bound (MaxScans, MaxBlockVisits) and the memory estimate at once. Refusing the byte (option
  B) would refuse files libjpeg and Go accept on purpose, for no extra safety.

  **Checked in the code by the decider:** Read internal/avatar/process.go (Process, walkJPEG, skipEntropy, decodeCost) and Go
  1.27.5 image/jpeg reader.go and scan.go. walkJPEG still returns `sh, nil` at `data[off] != 0xFF` (line 383); the decoder's
  loop `for d.tmp[0] != 0xff` (reader.go:542) skips the byte and goes on. Pre-assessment right on all three points: (1) a stray
  0xFFD8 is no way in: the decoder reads a length and its default branch returns UnsupportedError("unknown marker"); (2) with
  the byte before the frame header the walk returns components 0 and progressive false, so decodeCost charges 1 byte a pixel and
  MaxDecodeBytes and the workmem charge are passed too (from the formula, not measured); (3) the other differences only make the
  walk count more. I also checked the two early returns the pre-assessment did not name: EOI ends both readers (findRST fails
  with "bad RST marker" on any marker but 0x00, 0xFF and the expected RST, so no scan is read past an EOI), and a truncated or
  short segment fails the decoder. One imprecision: the walk need not end at 0xD8; stepping over it as today only over-counts.


### SRL-CLILOGIN-1: Revoking all tokens, ending sessions or disabling a user also ends the command-line logins that user approved and nobody collected yet

- **Findings:** SR-068
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. Rule: when a user's credentials are withdrawn, the logins that user approved and that no tool collected expire in the same transaction. One statement in login.sql: expires_at = now() where decided_by is the user, status is approved and the login has not expired; a second form without the user for the end of every session.
  2. Where it runs, each as the first statement of the transaction, before the user's row is locked or written: token RevokeAll (before IdentityLockPrincipal); session EndForPrincipal (before LockPrincipal; covers EndPrincipalSessions of the API and of `quader admin sessions end --user`), EndOne and EndExcept; principal disableUserTx (before the status is set, with or without the revocation of tokens); EndAll in its first transaction.
  3. Reason for the position: a poll locks the login's row first and the user's row second; the same order here means no deadlock. A poll that was first has minted, and RevokeAll revokes that token with the others.
  4. Decision: it is broad on purpose. Ending one session ends every uncollected approval of that user, since the row does not record which session approved; the price is one repeated login. Not chosen: storing the approving session and asking session.Standing at the mint (a column, the session carried to Approve, a sign-out right after approving would end the login, and RevokeAll would still need this statement).
  5. Not touched: the plain sign-out, a timeout, an eviction, a re-authentication, deleting a user (the mint finds no approver) and the local administrator (approves nothing).
  6. What is left is written down: an approval given by a request the ended session still authenticated commits after the statement, within auth.revocation_bound, as a token created that way does.
- **Where:** internal/meta/postgres/queries/login.sql and the generated internal/meta/postgres/q; internal/auth/session/end.go (EndForPrincipal, EndOne, EndExcept, EndAll); internal/auth/token/revoke.go (RevokeAll); internal/auth/principal/manager.go (disableUserTx); test/integration/login/cli_login_test.go
- **Tests:** Integration, area login, subtests in the existing environment of cli_login_test.go, each a started and approved npm login (a few rows), then one act, then a poll that must answer 404 with no new api_token row: revoke own tokens; end the other sessions; end one session; an administrator ends the user's sessions; disable and enable the user. One more with the device grant answering expired_token, and EndAll through the store. Seven small subtests, expected under two seconds together for the login leg (not measured). A unit test cannot show it: the rule is a statement inside a transaction.
- **Gate:** conventions, login, identity, idapi
- **Docs:** docs/spec/identity-and-authentication.md R-AUTH-034 (step 3), R-AUTH-036, R-AUTH-029 (revoke all), R-AUTH-010 (ending sessions); docs/security/command-line-login.md (a paragraph on the rule, and the remainder of point 6 as a gap with a new H number under "What this does not cover"); docs/manual/use/access-tokens.md and the manual page that describes ending sessions, one sentence each.
- **Depends on / collides with, by its decider:** SRF-AUTH-1 changes internal/auth/session/store.go, another file of the same package: no collision, either order. SR-001 landed in principal/manager.go; this package adds one call in disableUserTx. A package of another group for SR-264 (token settings) may touch internal/auth/token: revoke.go is changed in RevokeAll only.
- **What a user or administrator notices:** A waiting terminal is told its login expired when the approving user's tokens are all revoked, sessions are ended or the account is disabled before it collects; the login is started again.
- **Shares files with** (not built side by side): SRL-IDLINK-1
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-068** (holds as reported): An approved command-line login still mints its token after the approver's sessions ended and tokens were revoked

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: withdrawing a user's credentials ends the user's approved, uncollected logins | One statement: set expires_at to now() for the rows with decided_by = the user and status approved. It runs in the same transaction as RevokeAll, EndPrincipalSessions, EndExcept, EndOne, DisableUser and, for all users, `quader admin sessions end --all`. It stands before the user's row is locked, the order a poll takes, so the two do not deadlock; a poll that was first has its token revoked by RevokeAll with the others. | The waiting terminal is told the login expired: npm falls back to its password prompt, a device or terraform login ends with an error and is started again. Nobody else notices; normally a login is collected within seconds. | No new column, no migration, no check in the poll. The index on decided_by exists. Revoking tokens means all of them, also the one about to be minted. | Ending one session also ends an approval that another session of the same user gave. Six callers must hold the statement. |
  | B: store the approving session and check it at the mint | A column with the approving session's ID; mint calls session.Held, as a batch of a delete job does. RevokeAll still needs the statement of A, since it withdraws no session. | As A, but only for logins of the withdrawn session. A sign-out between approval and collection refuses the login too. | Exact, and the rule the jobs have. | A migration, a second mechanism beside the one RevokeAll needs, and more to test for a window of seconds. |
  | C: document it beside H-15 | A gap on docs/security/command-line-login.md. | None. | No code. | It breaks the promise of the button an attacked user reaches for. |

  **Chosen:** Option A, in SRL-CLILOGIN-1. One statement sets expires_at to now() for the logins a user approved that nobody
  collected (decided_by = the user, status approved, not expired). It runs as the first statement of the transaction, before the
  user's row is locked or written, in: token RevokeAll, session EndForPrincipal (so EndPrincipalSessions), EndOne, EndExcept and
  principal disableUserTx; EndAll runs it for every user in its first transaction. A plain sign-out, a timeout, an eviction and
  a re-authentication do not.

  **Why:** It makes "end everything" true without a schema change, and RevokeAll needs it under every option. Being broad
  (ending one session ends every uncollected approval of the user) costs one repeated login. The order before the row lock is
  the order a poll takes, so the two do not deadlock.

  **Checked in the code by the decider:** Read clilogin/decide.go (Approve), service.go mint (consumes the row, then CreateTx as
  decided_by), every CLILogin* query of login.sql (no statement elsewhere writes cli_login; index cli_login_decided_by exists),
  session/end.go, token/revoke.go RevokeAll and principal/manager.go disableUserTx. Pre-assessment right on the flaw and on the
  lock order (a poll locks the cli_login row, then the owner's row with FOR UPDATE). Corrections: disableUserTx ends sessions
  with its own statement (IdentityEndSessions), not through EndForPrincipal; EndOne and EndExcept are called by the sessions
  API, the plain sign-out is HandleLogout and none of the six. Its option B exists in the repository as session.Standing
  (Q-AUTHZ-261, Q-AUTHZ-262): exact, but it needs a column, the approving session's ID carried to Approve, and it would let a
  sign-out right after an approval end the login; RevokeAll would need the statement anyway. What option A leaves: an approval
  by a request the ended session still authenticated (within auth.revocation_bound) commits after the statement; the same holds
  for a token created that way. Deadlocks are retried (internal/meta/postgres/retry.go, 40P01).


### SRL-CONNECT-1: Connecting an account at a CI provider starts only from Quader's own pages, not from a link in a mail or on another site

- **Findings:** SR-065
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. Rule: GET /auth/connect/{provider}/start continues only for a request of Quader's own origin. Enforced in HandleConnectStart with session.SameOrigin(r, h.o.Origin(r)): Origin equal to the base URL's origin, or no Origin and Sec-Fetch-Site same-origin. The check of two values goes.
  2. The refusal stays the redirect to Connected accounts with connect=failed; no flow cookie is set and Accounts.Start is not called.
  3. Decision: the route stays a GET. A POST would need the provider redirect past `form-action 'self'` or a second API answer.
  4. No UI change: the link on Connected accounts and navigation.assign in the three dialogs are navigations of Quader's own page. The builder confirms once in a real browser that both send Sec-Fetch-Site same-origin (a run, written into the report, not a test).
  5. The integration helper that opens the start sends the header a browser sends.
- **Where:** internal/api/login/connect.go (HandleConnectStart and its comment); internal/api/login/login_test.go or a connect_test.go beside it; test/integration/login/ci_accounts_test.go (the helper at line 77)
- **Tests:** Unit, internal/api/login, one table, no payload, milliseconds: with a session cookie, no header, `none`, `same-site`, `cross-site` and a foreign Origin each redirect to connect=failed and set no cookie; the service behind is one that fails the test when Start is reached (the builder picks the cheapest way, a small interface in Options if needed). The positive row is the existing integration test of the connect in area login, which now sends `Sec-Fetch-Site: same-origin`: no new integration test, no added seconds.
- **Gate:** conventions, login
- **Docs:** docs/spec/identity-and-authentication.md R-AUTH-047 (the bullet on the browser routes, lines 4290 to 4292); docs/security/connected-accounts.md (the start's origin rule); the manual page on connected accounts only if it describes the start address.
- **Depends on / collides with, by its decider:** None of the existing plan. SR-256 (another group of this assessment) is the same missing guard on HandleStart with purpose=reauth in internal/api/login/login.go: if its reader chooses the fix, it is one more condition and two table rows in this package's test and should land with it or after it.
- **What a user or administrator notices:** Connect buttons work as before; a start address opened from outside lands on Connected accounts with the failed message.
- **Settled across the groups (this holds where it differs from the points above):** No merge. Left as decided beside SRL-IDLINK-1, which documents SR-256 (the sibling start with purpose=reauth in internal/api/login/login.go) instead of guarding it: this package guards the connect start only. If the owner wants both starts alike, it is one more condition and two rows of this package's table.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-065** (holds as reported): The connect start changes state on a GET and refuses only two values of Sec-Fetch-Site

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: require the session's same-origin rule on the GET | HandleConnectStart refuses unless session.SameOrigin(r, base origin) holds: Origin equal to the base URL's, or Sec-Fetch-Site same-origin. An absent header and `none` are refused. The refusal stays today's redirect to Connected accounts with connect=failed. | Connect buttons work as before. Opening the start address by hand or from a mail lands on Connected accounts with the message that the connection failed; one click on Connect there works. | One condition, an existing function, and the rule the local login already has. The start is no address anyone bookmarks. | The integration helpers must send the header a browser sends. |
  | B: make the start a POST with the CSRF token | A POST route, a form or fetch in the UI at four places, and the redirect to the provider after it. | None visible. | The textbook form for a request that changes state. | The UI's policy is `form-action 'self'` (internal/webui/csp.go), and browsers may apply it to the redirect after a form, so each provider would need an opening in the policy, or the API must return the address for the page to open. More code for the same protection. |

  **Chosen:** Option A, in SRL-CONNECT-1. HandleConnectStart continues only when session.SameOrigin(r, h.o.Origin(r)) holds; the
  two-value check goes. An absent header, `none`, `same-site`, `cross-site` and a foreign Origin get today's redirect to
  Connected accounts with connect=failed, with no flow cookie and no call of Start. The route stays a GET.

  **Why:** One condition with an existing function, the rule R-AUTH-012 already states and the local login already applies. A
  POST would need the redirect to the provider past `form-action 'self'` or an extra API answer, for the same protection.

  **Checked in the code by the decider:** Read internal/api/login/connect.go: HandleConnectStart refuses only Sec-Fetch-Site
  cross-site and same-site, then passes the raw session cookie to Accounts.Start. session.SameOrigin
  (internal/auth/session/csrf.go:77) is the wanted rule and the local login uses it with h.o.Origin(r) (login.go:219, :244). The
  UI reaches the start by a link (web/src/app/features/profile/connected-accounts.ts:124, :241) and by navigation.assign in
  mapping-editor.ts, provisioning-dialog.ts and delegation-form.ts: all navigations of Quader's own page. Pre-assessment right.
  Two things it did not check: (1) a GET navigation carries no Origin header, so only Sec-Fetch-Site decides, and browsers send
  it only to HTTPS or localhost; that is no loss, because the session cookie is Secure (session/cookie.go SetCookies), so a
  browser session exists only there. (2) Options.Accounts is a concrete *account.Service, so its unit row "never call
  Accounts.Start" cannot be written as stated. Not run: what a real browser sends for these navigations (taken from the Fetch
  Metadata rules).


### SRL-OIDCEMAIL-1: An e-mail address read from a custom claim is no longer treated as verified by the provider

- **Findings:** SR-067
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. Rule: `email_verified` vouches only for the standard claim `email`. Enforced in mapClaims: EmailVerified is set only when the provider's claims.email (after defaults) is `email`.
  2. The configuration's validation of a provider refuses require_verified_email: true together with another claims.email, with a message that names both keys, because every sign-in would fail.
  3. Decision: no setting for a second flag claim; nobody has shown a provider that needs one, and a wrong value would open the hole again.
  4. Consequence stated in the docs: at a public issuer with a mapped e-mail claim, an account created ahead is claimed by its subject only.
- **Where:** internal/auth/oidc/claims.go (mapClaims); internal/config/login.go (AuthOIDCProvider validation); internal/auth/oidc/oidc_test.go; internal/config/login_test.go
- **Tests:** Unit, internal/auth/oidc: claims.email `contact` with {email, email_verified: true, contact} gives EmailVerified false; the default mapping still gives true. Unit, internal/config: require_verified_email with claims.email `contact` is refused and the message names both keys. Bytes, milliseconds. No integration test.
- **Gate:** conventions, login
- **Docs:** docs/spec/identity-and-authentication.md R-AUTH-007 (the e-mail row) and Q-AUTH-667 (one line); docs/manual/administer/sign-in-and-identity.md (claims.email and require_verified_email, with the consequence for accounts created ahead at a public issuer); docs/security/login-and-sessions.md.
- **Depends on / collides with, by its decider:** None of the existing plan (SR-001 landed in idtoken.go and provisioner.go, not in the mapping). Shares the area login with SRL-CONNECT-1 and no file: the two can be gated in one chain.
- **What a user or administrator notices:** Only with a mapped e-mail claim: addresses show as unverified, a pending account at a public issuer is claimed by subject, and a configuration that also sets require_verified_email does not start and says why.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-067** (holds as reported): `email_verified` is read from the fixed claim while the address comes from the configurable e-mail claim

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the flag counts only for the standard claim, and a contradictory configuration does not start | mapClaims sets EmailVerified only when claims.email is `email`. The configuration's validation refuses require_verified_email together with another e-mail claim, because every sign-in would fail, and says so. | With a mapped claim, users show an unverified address, and at a public issuer a waiting account is claimed by its subject, which the administrator enters (Q-AUTH-671). The person sees the existing page that says what to do. With the default nothing changes. | It is what OpenID Connect says the flag means. No new setting. Two short conditions. | An operator whose provider vouches for the mapped claim too cannot say so. |
  | B: a setting claims.email_verified | A second claim path, required when claims.email is not `email`. | One more setting for the administrator. | Covers a provider with its own flag for its own claim. | A setting for a case nobody has shown, and a wrong value opens the hole again. |
  | C: refuse a mapped e-mail claim at a public issuer at start-up | Validation only; the mapping stays. | Such a configuration does not start. | The clearest message. | Refuses a harmless configuration (display and search only) and leaves require_verified_email and the stored flag wrong at a private issuer. |

  **Chosen:** Option A, in SRL-CLAIMS-1. mapClaims sets EmailVerified only when the provider's claims.email is the standard
  claim `email`. The configuration's validation refuses require_verified_email: true together with another claims.email and
  names both keys, because every sign-in would fail. No new setting.

  **Why:** `email_verified` speaks of the claim `email` only (OpenID Connect); two short conditions stop it vouching for another
  value. A second setting for a provider-specific flag would be a setting for a case nobody has shown.

  **Checked in the code by the decider:** Read internal/auth/oidc/claims.go: mapClaims reads the address from cfg.Claims.Email
  (line 84) and the flag from the fixed claim `email_verified` (emailVerified, line 158), and require_verified_email tests that
  flag (line 103). internal/auth/principal/pending.go: at a public issuer a pending link is claimed by EmailVerified and an
  equal stored address. internal/config/login.go: Defaulted sets claims.email to `email` when empty; nothing ties the two keys.
  Pre-assessment right. Not verified by anyone: whether a common public provider offers an e-mail claim its users set freely.


### SRL-THROTTLE-1: Rejected credentials and CI token exchanges from one IPv6 network are counted together, so changing the address no longer escapes the limit

- **Findings:** SR-066
- **Size:** S (half a day)
- **Wave:** 1
- **What is built:**
  1. Rule: every limit keyed by a client address counts an IPv6 address as its /64. Enforced in one constructor: NewAddressThrottle builds the bucket as scope + AddressBucket(address).
  2. The stage gets one helper that returns the throttle of a request; validate, tokenRequest, the download grant (grant.go) and the link (link.go) use it, and countFailure counts on the same throttle. No place of internal/auth builds a bucket from addr.String() afterwards.
  3. npm's legacy login and the Bastion token recognition get the fold through the constructor they already call.
  4. CheckAddress of the CI token exchange takes the folded bucket (AddressBucket or limits.AddressPrefix, whichever the import rules allow).
  5. Decision: exemptions stay judged on the full address, before the fold.
- **Where:** internal/auth/limiter.go (NewAddressThrottle), stage.go (validate, countFailure, tokenRequest), grant.go, link.go; internal/ci/exchange_service.go (CheckAddress); internal/auth/stage_test.go, internal/ci/exchange_service_test.go
- **Tests:** Unit, internal/auth/stage_test.go beside the 300-times test, LocalLimiter with a budget of 3, no data, milliseconds: rejected Bearer tokens, a malformed one, a grant and a link from different addresses of one /64 share the budget and the next gets 429; an address of the neighbouring /64 is still validated; an exempt address is not throttled. Unit, internal/ci: two addresses of one /64 take from one bucket and an exempt one from none. The existing integration tests stay; no added seconds.
- **Gate:** conventions, identity, login, ci
- **Docs:** docs/spec/identity-and-authentication.md R-AUTH-038 (the row of auth.credential_failures: an IPv6 address as its /64) and a line at Q-AUTH-90; docs/spec/ci-federation.md R-CI-021; docs/security/tokens-and-credentials.md H-82 (a shared /64 counts together like a shared IPv4 address); docs/security/ci-federation.md (the row of ci_exchange_address); docs/manual/administer/tokens.md (line 125) and the reference line of auth.rate_limit.failures_per_address.
- **Depends on / collides with, by its decider:** None of the existing plan: SRF-EDGE-1 changes internal/httpserver, SRF-CI-1 internal/ci/journal_replay.go, SRF-CIGRANT-1 the mapping's validation.
- **What a user or administrator notices:** IPv6 clients of one /64 share one budget of rejected credentials and one of CI token exchanges; IPv4 clients notice nothing.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-066** (holds as reported): The failed-credential throttle counts an IPv6 client per address, not per /64

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: one constructor builds the bucket, folded to /64 | NewAddressThrottle builds its bucket with AddressBucket, and the stage's five places go through it (countFailure calls Count on the same throttle; grant and link reuse tokenRequest). The CI exchange takes its address limit on the same folded bucket. The exemption by auth.rate_limit.exempt_cidrs stays judged on the full address. | IPv4 clients notice nothing. IPv6 clients of one /64 share one budget of rejected credentials, as they already share the sign-in and anonymous budgets. Credentials validated recently keep working while the network is throttled. | Removes five copies of the same condition, so the next place cannot forget the fold. It is the rule R-AUTH-038 and R-LIM-002 already have. | In a cloud subnet of one /64, one client with a stale token can throttle its neighbours (H-82, now also for IPv6). The exemption list is the existing way out. |
  | B: document it | A gap beside H-82. | None. | No code. | The fix is smaller than the paragraph, and an unauthenticated flood without a bound is what the limiter exists for. |

  **Chosen:** Option A with the CI exchange, in SRL-THROTTLE-1. NewAddressThrottle builds its bucket as scope +
  AddressBucket(address); the stage gets one helper that returns NewAddressThrottle for the request, used by validate,
  tokenRequest, the download grant and the link, and countFailure counts on the same throttle, so no place builds a bucket by
  hand. CheckAddress of the CI exchange takes the folded bucket. The exemption (auth.rate_limit.exempt_cidrs, the exchange's
  exempt list) stays judged on the full address.

  **Why:** It is the rule every comparable limit already has, and one constructor means the next place cannot forget the fold.
  An unauthenticated flood without a bound is what this limiter exists for.

  **Checked in the code by the decider:** Read internal/auth/limiter.go (NewAddressThrottle: bucket `scope + addr.String()`;
  AddressBucket folds IPv6 to /64 right below) and the five places that build the bucket from the full address: stage.go:549,
  :573 (countFailure), :772, grant.go:83, link.go:109. NewAddressThrottle's two callers are wire_clilogin.go:54 and
  wire_bastion.go:290. internal/ci/exchange_service.go CheckAddress takes src.ClientAddr unfolded for ci_exchange_address. The
  folded siblings exist (limits.AddressPrefix, auth.AddressBucket in oidc/service.go:320 and tokens_api.go:851). R-AUTH-038's
  table says "client address" for credential_failures and "/64" for flow_starts. Pre-assessment right, including the CI exchange
  the report missed.


### SRL-GROUPGUARD-1: Only someone who may bind roles can make a role holder external or internal through a group

- **Findings:** SR-070
- **Size:** S (half a day)
- **Wave:** 3
- **What is built:**
  1. Rule (Q-AUTHZ-69 on a second road): the external status of a user who holds a system role changes only for a caller with roles:write, in both directions. Enforced in internal/auth/principal, in the transaction of the change, with the existing refusal (403 naming roles:write, with its authz.denied event).
  2. changeMembers: when the group marks its members external, the user members added or removed are asked for a role (directly or through a group); one holds one and the caller lacks roles:write: refused. One statement for the batch, not one per member.
  3. UpdateGroup: when the patch really changes membersExternal, one EXISTS query asks whether any user member of the group holds a role; if so, roles:write is required. Turning the switch on an empty group or one without role holders stays identities:write.
  4. DeleteGroup of a marked group: the same query and requirement. This is the roles:write half of SR-253; its recent sign-in mark is not part of this package.
  5. Only users count (R-AUTH-044: no other kind carries the status). SCIM and the admin command pass as today (Q-AUTHZ-380). Creating a group is no road (the switch is set by PATCH only) and auto-join applies to new users only.
  6. Written down as a gap: a marked group named after a group of the identity provider is filled by the sign-in's group synchronization, which asks nobody.
- **Where:** internal/auth/principal/groups.go (changeMembers, UpdateGroup, DeleteGroup), guards.go (a guard over a group's user members and over a list of members); internal/meta/postgres/queries/identity.sql (the queries beside IdentityHoldsRole) and the generated q; test/integration/identity/guards_test.go
- **Tests:** Integration, area identity, subtests of TestR_AUTHZ_011_IdentitiesWriteDoesNotReachTheRoles, which has the security administrator and the environment: adding a role holder to a marked group from the group's side and from the user's side, turning the switch on for a group with a role holder in it, turning it off, removing the role holder and deleting the group are each 403 naming roles:write; the same six acts for a user without a role succeed; a service account with a role in a marked group does not block. A few rows and about fifteen requests, expected under a second (not measured). The rule is a query inside the transaction, so a unit test would show a fake.
- **Gate:** conventions, identity, idapi, authz
- **Docs:** docs/spec/authorization.md Q-AUTHZ-69 (the list of what needs roles:write) and R-AUTHZ-011; docs/spec/identity-and-authentication.md R-AUTH-044 (the table's rows for the switch and the membership); docs/security/permissions.md (the guard, and the group-synchronization road as a gap with a new H number under "What this does not cover"); docs/security/visibility.md; docs/manual/administer/permissions.md (what a security administrator cannot do with a group that marks its members external).
- **Depends on / collides with, by its decider:** Collides with whatever package another group of this assessment cuts for SR-253 (DeleteGroup in groups.go, deleteGroup in api/openapi.yaml) and for SR-075 or SR-254 (guardRoleHolder in guards.go): this package lands first, they build on its guard. SRF-GROUPUI-1 of the existing plan changes only the UI's member picker; if it lands later, its picker should show this 403 like the other refusals. SR-001 landed in the same package (the local administrator is no group member), nothing to wait for.
- **What a user or administrator notices:** A security administrator gets 403 naming roles:write for the six acts above when a role holder is concerned; an administrator does them. SCIM and everybody without a role holder in the group notice nothing.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-070** (holds as reported): A group that marks its members external takes a role holder without roles:write

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: the external status of a role holder needs roles:write on every road, both directions | changeMembers: when the group marks its members external, guardRoleHolder is asked for each user added or removed. UpdateGroup, when the switch really changes, and DeleteGroup of a marked group ask once whether any member holds a role: one EXISTS query, no loop over members. The check runs in the transaction of the change, as today. | A security administrator gets the existing 403 naming roles:write when the change touches a role holder; everybody else is managed as before. Administrators and SCIM notice nothing. | One sentence covers it: who holds a role is changed only by who may bind roles (Q-AUTHZ-69). The user's own flag already follows it. | One auditor in a partner group blocks a security administrator from switching the group; an administrator has to do it. The refusal should say that a member holds a role. |
  | B: guard only the marking, not the lifting | The report's fix: additions and turning the switch on. | As A for marking. | Smaller. | Leaves the direction that widens access, which matters more, and SR-253 open. |
  | C: document it as narrowing only | State that marking takes access away, like ending sessions, which Q-AUTHZ-69 leaves outside the guard. | None. | No code. | The own flag is guarded, so two roads to one status would keep different rules; the lifting direction does not only take away. |

  **Chosen:** Option A, in SRL-GROUPS-1. The external status of a user who holds a system role changes only for a caller with
  roles:write, in both directions, on the three manual roads: changeMembers, when the group marks its members external, asks for
  each user added or removed; UpdateGroup, when the switch really changes, and DeleteGroup of a marked group ask once whether
  any user member holds a role (one EXISTS query). The refusal is the existing 403 naming roles:write. SCIM and the admin
  command pass as today (Q-AUTHZ-380). The group-synchronization road is written down as a gap.

  **Why:** It is Q-AUTHZ-69's rule on a second road to a status whose first road is already guarded; guarding only the marking
  would leave the direction that widens access. It closes the roles:write half of SR-253 (DeleteGroup) with the same query.

  **Checked in the code by the decider:** Read internal/auth/principal/groups.go: changeMembers guards only the group
  (guardRoleHolder(g.id), line 591), UpdateGroup the same (line 293), DeleteGroup the same (line 439); guards.go; external.go
  externalOf; manager.go UpdateUser, which asks guardRoleHolder for the user on every change (line 715). Q-AUTHZ-69 (b) is the
  rule: every change of a role holder needs roles:write. Pre-assessment right, also on the lifting direction. Roads I checked
  beyond it: createGroup cannot set the switch (IdentityInsertGroup has no such column, only PATCH turns it); auto-join is
  applied when a user is created (manager.go:391, provisioner.go:232), so it marks no existing role holder; only users carry the
  status. One road stays: a marked group named after a group of the identity provider is filled by the sign-in's group
  synchronization, which has no caller to ask.


### SRL-CRYPTODOC-1: The security pages say where TLS 1.2 and RSA are still accepted, why, and how to switch them off

- **Findings:** SR-064, SR-069
- **Size:** S (half a day)
- **Wave:** 4
- **What is built:**
  - Documentation only, no code and no test; it writes down the two findings judged `document`.
  1. SR-064: a gap on docs/security/transport-encryption.md under "What this does not cover" (new H number): the client, endpoint and operations listeners accept TLS 1.2 by default and an RSA certificate when the operator loads one; the reason (clients that end at TLS 1.2, nuget.exe on Mono as docs/developer/e2e.md records; the key type is the issuing CA's); what holds (TLS 1.3 preferred with the toolchain's hybrid post-quantum key exchange, forward secrecy on 1.2, no RSA key exchange); the strict setting (min_version 1.3 with an ECDSA certificate) and which client it shuts out.
  2. SR-069: R-AUTH-048 states why RS256 is admitted (asked for last, taken only from an authenticator that offers nothing else; which devices those are was not tested); a decision block "Decided by the development agent" with the options keep and remove and the choice keep; a gap on docs/security/login-and-sessions.md (new H number).
  3. Every value shown is read from the code first (internal/httpserver/tls.go, internal/config/tls.go, internal/config/login.go, web/src/app/core/security-key.ts).
- **Where:** docs/security/transport-encryption.md; docs/spec/architecture.md (R-ARCH-035 names the gap); docs/manual/operate/tls-and-certificates.md; docs/spec/identity-and-authentication.md (R-AUTH-048 and the new decision block, with its line in docs/decisions.md); docs/security/login-and-sessions.md
- **Tests:** None. The gate's link and anchor checks of the documentation run as for every change.
- **Gate:** conventions
- **Docs:** As listed under where.
- **Depends on / collides with, by its decider:** None. It reserves two H numbers and one Q-AUTH number after the last reserved (H-4809 at the time of reading).
- **What a user or administrator notices:** None in the product; an administrator finds both trade-offs and the strict settings in the documentation.
- **Decisions** (made by the deciding agent; each becomes a decision block of the specification):

  **SR-064** (holds as reported): The listeners accept RSA certificates and offer RSA-authenticated TLS 1.2 suites, and TLS 1.2 is the default

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: TLS 1.3 only between Quader's own pods; the client listeners stay and the gap is documented | NewLinkListenerTLS and NewLinkTLS set TLS 1.3 as a constant and no longer read server.tls.min_version. The client, endpoint and ops listeners keep 1.2 as the default. docs/security/transport-encryption.md gets a gap under "What this does not cover": which clients force TLS 1.2, that RSA certificates are accepted because the operator's CA decides them, and that 1.3 with an ECDSA certificate is the stricter setting. The manual page names the setting `tls.minVersion: "1.3"`. | Clients notice nothing. An administrator finds the trade-off and the existing setting in the manual. | The policy holds where Quader decides both ends, without a new setting. No package client is refused. | The client listener keeps the deviation. Both pod ends already prefer 1.3, so the code part gains little. |
  | B: the report's fix (default 1.3, refuse or warn on RSA, drop the RSA suites) | Change the defaults in config and chart, check the leaf's key type at load, and shorten cipherSuites. | nuget.exe on Mono, and any other client limited to TLS 1.2, fails against a default installation. An operator whose CA issues RSA certificates cannot start the listener, or loses those clients. | The strictest reading of the policy. | It breaks a client the repository tests, in the plain path, for a risk no attacker uses today. The policy itself excepts what the ecosystem forces. |
  | C: document only | The gap of option A without the code change. | None. | No code. | Leaves the one place where the policy costs nothing. |

  **Chosen:** No code. Written by SRL-POLICY-1: docs/security/transport-encryption.md gets a gap under "What this does not
  cover" (new H number): a client listener accepts TLS 1.2 by default and an RSA certificate when the operator loads one; why
  (package clients that end at TLS 1.2, nuget.exe on Mono as tested; the certificate's key type is the issuing CA's); what holds
  anyway (TLS 1.3 is preferred and offers the toolchain's hybrid post-quantum key exchange, TLS 1.2 is forward secret, no RSA
  key exchange); and the stricter setting (`server.tls.min_version: "1.3"`, chart `tls.minVersion`, with an ECDSA certificate).
  The same two sentences in docs/manual/operate/tls-and-certificates.md where min_version is described, and R-ARCH-035 names the
  gap.

  **Why:** The report's fix (default 1.3, refuse RSA pairs, drop the RSA suites) refuses a client the repository tests and every
  operator whose CA issues RSA, for a risk no attacker uses. The setting for the strict case exists. Pinning the links to 1.3
  would cost a gate over four areas and change no handshake.

  **Checked in the code by the decider:** Read internal/httpserver/tls.go (tlsVersion: "" and "1.2" are TLS 1.2; cipherSuites
  lists three ECDHE_RSA suites; no key type check), internal/config/tls.go (default "1.2"), link_tls.go (both link ends take
  server.tls.min_version) and all ten callers of NewLinkTLS and NewLinkListenerTLS in internal/app: every link end is Quader's
  own Go code. R-ARCH-035 states "Minimum TLS 1.2 (default) or 1.3, TLS 1.3 preferred". docs/developer/e2e.md:2616 records that
  Mono's TLS ends at 1.2, so nuget.exe cannot reach a listener with min_version 1.3. Pre-assessment's facts are right. Its
  recommended code part (TLS 1.3 as a constant on the links) changes nothing in practice: two Go ends already negotiate 1.3, and
  TLS 1.3 carries its own downgrade protection (from knowledge of crypto/tls, not run). Not verified by me: the chart's ECDSA
  P-256 default (helm-values.md:618).

  **SR-069** (holds as reported): RSA (RS256) is accepted for the local administrator's security key

  | Option | What | Effect | For | Against |
  |---|---|---|---|---|
  | A: keep RS256 as a stated exception | No code. R-AUTH-048 and docs/security/login-and-sessions.md say that ES256 and EdDSA are asked for first, and that RS256 is admitted only because the passkey built into a Windows computer may sign with nothing else. | Nothing changes. | An administrator on Windows can use the computer's own passkey. The policy already excepts what the ecosystem forces. | RSA stays in the sign-in of the most powerful account. |
  | B: remove RS256 | Parse refuses an RSA key and names ES256 and EdDSA. The RSA branch of verifySignature, the page's third algorithm, the constant and the RSA half of the software authenticator in tests go. | An administrator whose Windows passkey can only sign with RSA cannot register it and needs a hardware key or a phone passkey; the page says the algorithm is not accepted. | The policy without an exception, and less code. A key for emergencies is best a separate hardware key anyway. | May exclude the built-in passkey of Windows computers, against the wish that passkeys can be registered. |

  **Chosen:** No code; RS256 stays. Written by SRL-POLICY-1: (1) R-AUTH-048 says why RS256 is admitted: ES256 and EdDSA are
  asked for first, RS256 is taken only from an authenticator that offers nothing else, and which devices those are was not
  tested. (2) A decision block on docs/spec/identity-and-authentication.md, "Decided by the development agent", with the two
  options (keep as a stated exception; remove RS256 from Parse, verifySignature, the page's list and the test authenticator) and
  this choice, so it stands until the owner objects. (3) docs/security/login-and-sessions.md gets a gap under "What this does
  not cover" (new H number): the local administrator's key may be an RSA key; dormant until an operator declares one; the remedy
  is to declare ES256 or EdDSA keys only.

  **Why:** No attacker is involved: the operator writes the public key into the values, and RSA is used only where the device
  offers nothing else. Removing it could refuse a real authenticator, against the owner's wish that passkeys can be registered;
  keeping it is the behaviour the spec states. I did not make it a question: the policy's own exception covers what a third
  party forces, and the decision block lets him reverse it in one word.

  **Checked in the code by the decider:** Read internal/config/login.go Parse (admits *rsa.PublicKey from the minimum bit
  length), internal/auth/oidc/securitykey.go verifySignature (PKCS#1 v1.5 with SHA-256) and web/src/app/core/security-key.ts
  (offers -7 ES256, -8 EdDSA, -257 RS256 in that order, so an authenticator that can do better does not pick RSA). R-AUTH-048
  names RS256 without a reason; Q-AUTH-615 is the owner's choice of security keys and passkeys, "mehrere". The review's own
  inventory classes this use once as own and once as third-party (cryptography.md:53, :426). Pre-assessment's facts right. Not
  verified by anyone: which authenticators offer RS256 only (said of the platform authenticator of Windows computers).


## Not fixed by a change of its own

### SR-064: document

The listeners accept RSA certificates and offer RSA-authenticated TLS 1.2 suites, and TLS 1.2 is the default (holds as
reported).

**Chosen:** No code. Written by SRL-POLICY-1: docs/security/transport-encryption.md gets a gap under "What this does not cover"
(new H number): a client listener accepts TLS 1.2 by default and an RSA certificate when the operator loads one; why (package
clients that end at TLS 1.2, nuget.exe on Mono as tested; the certificate's key type is the issuing CA's); what holds anyway
(TLS 1.3 is preferred and offers the toolchain's hybrid post-quantum key exchange, TLS 1.2 is forward secret, no RSA key
exchange); and the stricter setting (`server.tls.min_version: "1.3"`, chart `tls.minVersion`, with an ECDSA certificate). The
same two sentences in docs/manual/operate/tls-and-certificates.md where min_version is described, and R-ARCH-035 names the gap.

**Why:** The report's fix (default 1.3, refuse RSA pairs, drop the RSA suites) refuses a client the repository tests and every
operator whose CA issues RSA, for a risk no attacker uses. The setting for the strict case exists. Pinning the links to 1.3
would cost a gate over four areas and change no handshake.

**Checked in the code by the decider:** Read internal/httpserver/tls.go (tlsVersion: "" and "1.2" are TLS 1.2; cipherSuites
lists three ECDHE_RSA suites; no key type check), internal/config/tls.go (default "1.2"), link_tls.go (both link ends take
server.tls.min_version) and all ten callers of NewLinkTLS and NewLinkListenerTLS in internal/app: every link end is Quader's own
Go code. R-ARCH-035 states "Minimum TLS 1.2 (default) or 1.3, TLS 1.3 preferred". docs/developer/e2e.md:2616 records that Mono's
TLS ends at 1.2, so nuget.exe cannot reach a listener with min_version 1.3. Pre-assessment's facts are right. Its recommended
code part (TLS 1.3 as a constant on the links) changes nothing in practice: two Go ends already negotiate 1.3, and TLS 1.3
carries its own downgrade protection (from knowledge of crypto/tls, not run). Not verified by me: the chart's ECDSA P-256
default (helm-values.md:618).

### SR-069: document

RSA (RS256) is accepted for the local administrator's security key (holds as reported).

**Chosen:** No code; RS256 stays. Written by SRL-POLICY-1: (1) R-AUTH-048 says why RS256 is admitted: ES256 and EdDSA are asked
for first, RS256 is taken only from an authenticator that offers nothing else, and which devices those are was not tested. (2) A
decision block on docs/spec/identity-and-authentication.md, "Decided by the development agent", with the two options (keep as a
stated exception; remove RS256 from Parse, verifySignature, the page's list and the test authenticator) and this choice, so it
stands until the owner objects. (3) docs/security/login-and-sessions.md gets a gap under "What this does not cover" (new H
number): the local administrator's key may be an RSA key; dormant until an operator declares one; the remedy is to declare ES256
or EdDSA keys only.

**Why:** No attacker is involved: the operator writes the public key into the values, and RSA is used only where the device
offers nothing else. Removing it could refuse a real authenticator, against the owner's wish that passkeys can be registered;
keeping it is the behaviour the spec states. I did not make it a question: the policy's own exception covers what a third party
forces, and the decision block lets him reverse it in one word.

**Checked in the code by the decider:** Read internal/config/login.go Parse (admits *rsa.PublicKey from the minimum bit length),
internal/auth/oidc/securitykey.go verifySignature (PKCS#1 v1.5 with SHA-256) and web/src/app/core/security-key.ts (offers -7
ES256, -8 EdDSA, -257 RS256 in that order, so an authenticator that can do better does not pick RSA). R-AUTH-048 names RS256
without a reason; Q-AUTH-615 is the owner's choice of security keys and passkeys, "mehrere". The review's own inventory classes
this use once as own and once as third-party (cryptography.md:53, :426). Pre-assessment's facts right. Not verified by anyone:
which authenticators offer RS256 only (said of the platform authenticator of Windows computers).

## Notes

The decider: Read only, in the checkout at 49a4e7d59a; nothing was built or run. Six of eight findings are fixed in six small
packages, two are documented (SRL-POLICY-1 writes them). No question for the owner. Where I left the pre-assessment: - SR-064:
its recommended code part (TLS 1.3 as a constant between Quader's pods) is dropped. Both link ends are Quader's Go code and
negotiate 1.3 today; the change would cost a gate over four areas and alter no handshake. - SR-068: option A kept, with three
corrections for the builder: disableUserTx ends sessions with its own statement and needs the call itself; EndOne and EndExcept
are API paths, the plain sign-out is HandleLogout; and the remainder (an approval by a request still authenticated within
auth.revocation_bound) is written down as a gap. - SR-069: not a question. RS256 stays as a stated exception with a decision
block of the development agent, so the owner sees it in docs/decisions.md and can reverse it. Reversing means: Parse refuses
RSA, the RSA branch of verifySignature, the third algorithm of web/src/app/core/security-key.ts and the RSA half of the test
authenticator go. - SR-070: I checked three further roads (create, auto-join, group synchronization); only the last stays open
and becomes a gap. Not verified by anyone: what a real browser sends as Sec-Fetch-Site for the UI's own navigations
(SRL-CONNECT-1's builder runs it once); which authenticators sign with RSA only; the memory figure of SR-063 (from the formula);
whether a public identity provider offers a freely settable e-mail claim; the run times of the integration subtests (estimates).
For the orchestrator: - SRL-CONNECT-1 and SRL-CLAIMS-1 share the area login and no file: one gate chain serves both. -
SRL-GROUPS-1 should land before any package another group cuts for SR-253, SR-075 or SR-254 (same guard, same files).
SRL-CONNECT-1 is where SR-256 belongs if its reader fixes it. - New H and Q numbers are reserved by each builder after the last
one in the plan's table (H-4809 when read).

The first reader: Read only, in the checkout at 49a4e7d59a; nothing was built or run. None of the code these eight findings
point at changed since the review, apart from nearby lines in principal/manager.go, provisioner.go and oidc/idtoken.go by the
landed SR-001 fix. Corrections to the report: - SR-063: the stray SOI marker is no way in, because the decoder refuses it. The
memory bound falls as well as the CPU bound. - SR-066: the CI token exchange's address limit (internal/ci/exchange_service.go
CheckAddress) has the same missing fold and is not in the finding. - SR-068: disabling and re-enabling a user within the ten
minutes leaves the approved login alive too. - SR-070: the lifting direction is open too; SR-253 reports it for deleting the
group only. Not verified: what a real browser sends as Sec-Fetch-Site for the UI's own navigations (taken from the Fetch
Metadata rules); that Windows Hello signs with RSA only; the memory figure of SR-063 (computed, not measured); whether a common
public identity provider offers an e-mail claim its users can set freely (SR-067). For SR-068 the builder must keep the lock
order (cli_login before the user's row). A deadlock would be retried by the database layer (40P01), but it is avoidable.
