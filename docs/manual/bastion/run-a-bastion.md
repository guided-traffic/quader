# Run a Bastion

Read a Bastion's health, act on its alerts, renew its token without an outage, and disable or remove it.

## Its state on the card

**Who:** `endpoints:read` reads the card; `endpoints:write` disables, enables, rotates and deletes
**Where:** main installation, **Admin area › Bastions**

A card starts folded: name, host, state, a warning and the actions; "+1" counts further warnings.

| Head or warning | Means | Do |
|---|---|---|
| **Connected** | A replica made contact within five minutes | Nothing |
| **No contact yet** | No replica has completed a handshake | Read the replica's log and the metrics below |
| **Contact lost** | No replica heard for five minutes, while not disabled | As for `QuaderBastionMainUnreachable` |
| "No replica has made contact from a listed address." | It connects from another one | [List the address](set-up-a-bastion.md#the-addresses-a-bastion-connects-from) |
| "Different versions" | The replicas run different releases | Wait for the rollout to end |
| "Deployment without contact" | One deployment is silent | Look at it |
| "Address not listed", "No address listed" | Its callers count as one address | [List the address](set-up-a-bastion.md#the-addresses-a-bastion-connects-from) |
| "Ingress below the flood figures" | The edge refuses before the Bastion's figures | Raise `edgeLimit.requestsPerSecond` |
| "1 of 3 replicas not heard for 12 minutes" | It may still serve | Look at that pod and its network. The warning ends when it is heard or replaced, at the latest after 7 days; while it owes a disable's confirmation, [later](#disable-or-delete-a-bastion) |
| "1 of 3 replicas has an older configuration" | A change of the card has not reached it within three minutes | Read its log; restart it |
| "1 of 2 replicas runs", "1 replica runs, at least 2 should" | Fewer than the chart asks for, for ten minutes | Find why: `kubectl get pods` in its namespace |
| "4 replicas run, the limits are divided by 3: together they admit more than set" | Without a Valkey, more replicas run for ten minutes than the chart names | Set `replicaCount` in the chart, or give it [a Valkey](set-up-a-bastion.md#a-valkey-of-the-bastions-own) |
| "1 of 2 replicas cannot reach Valkey and counts alone", "Valkey of the main installation" | Those replicas hold their own limits and blocks | Restore Valkey, or give it [one of its own](set-up-a-bastion.md#a-valkey-of-the-bastions-own) |
| "Web interface not built" | No base URL reported, one missing from `additional_base_urls`, or no request without a credential admitted | [Switch it on](web-interface.md#switch-it-on) |
| "Files through the main installation" | A connection the direct reads cannot use, or whose last direct read failed | [What it needs](direct-reads.md#what-it-needs) |
| "Token expires soon", "Token expired" | Under 30 days left, or none | [Renew the token](#renew-the-token) |

Open, **Replicas** lists the replicas that run or are silent, those to look at first. Each has its address, its version, how it
differs from the others, and the limits, blocks and cache it holds alone. Replaced ones stand behind one line, "14 earlier
replicas", for 7 days; `audit:read` adds a link to every contact in the audit log.

"1 unlisted contact" used this Bastion's token from an address its list does not hold, and counts nowhere. If that is not the
Bastion's, [renew the token](#renew-the-token).

### Whose the figures are

The line under **Now** says who counts the callers limited and the addresses blocked, and who keeps the cache:

| The line | Means |
|---|---|
| "Shared by 2 replicas: limits, blocks and cache." | They count together and share one bucket |
| "Limits and blocks are shared by 2 replicas; each has its own cache." | They count together; each has a volume |
| "Each of 2 replicas has its own limits, blocks and cache. …" | No Valkey: each replica counts its share alone, and the figures are the highest of one replica |
| "One replica holds this state." | One replica runs |
| "1 of 2 replicas cannot reach Valkey and counts alone." | Check the Valkey and that pod's network |
| "The configured Valkey is the main installation's; this Bastion does not use it." | Configure a Valkey of its own and roll out |

"At least 3 addresses blocked" or "not known": not every replica could count them through Valkey; the blocks hold. **Rules of this Bastion** under
**Details** has the tab **Blocks** with each address. "3 more blocks hold; the replica that set them no longer runs.": each ends at its
time.

### Its metrics

Every replica serves them on the ops listener, port 8081, for the chart's ServiceMonitor:

| Series | Healthy | Otherwise |
|---|---|---|
| `quader_bastion_main_reachable` | `1` | The handshake or the feed fails |
| `quader_bastion_base_url_mismatch` | `0` | The main installation does not write its host: check `server.additional_base_urls` |
| `quader_bastion_interface_mismatch` | `0` | The two sides speak different interface versions |
| `quader_bastion_main_token_refused` | `0` | The main installation refuses the token |
| `quader_bastion_token_remaining_seconds` | positive | Seconds the token has left |

`/metrics` asks for no credential by default; the chart's network policy admits only the `monitoring` namespace. For a bearer token
as well, name its Secret; the ServiceMonitor then sends it and must stand in the release's namespace:

```yaml
config:
  metrics:
    auth: static                             # default: none
secrets:
  metricsToken:
    existingSecret: quader-bastion-metrics   # example
    key: token                               # default
```

## While the main installation is unreachable

A replica sees it so when its handshake or its poll for revocations got no answer for `bastion.main.unreachable_after` (10 seconds),
and at once when its token or its version is refused. One slow answer changes nothing.

A replica serves cached artifacts and metadata to callers whose token it has checked, for the answer period plus the grace period
(`bastion.answers.period`, `bastion.answers.grace_period` in [configuration](../reference/configuration.md#bastion)). A token it has not
seen, and anything not cached, gets `503` with `Retry-After: 30`; one that was rejected before keeps its `401`. After both periods every
read answers `503`.

The replicas report their downloads and usage afterwards. One that crashes loses them; the
[cleanup rules](../administer/cleanup-rules.md#with-a-bastion) are told so and hold back.

## Alerts

With `metrics.prometheusRule.enabled` the chart renders its rules; `metrics.prometheusRule.disabledAlerts` leaves one out. The
thresholds come from the Bastion's gauges, not from chart values.

| Alert | Severity | Cause | Action |
|---|---|---|---|
| `QuaderBastionInterfaceMismatch` | critical | One side was upgraded without the other | Upgrade the other side to the same release ([Upgrades](../operate/upgrades.md)) |
| `QuaderBastionMainUnreachable` | critical | No replica reaches the main installation for 2 minutes | Check the main installation, your egress policy, the trust bundle, the token and base URL alerts |
| `QuaderBastionMainUnreachableSingleReplica` | warning | Some replicas do not reach it | That pod's network or node |
| `QuaderBastionGraceExhausted` | critical | Unreachable beyond both periods: every read answers `503` | Restore the connection |
| `QuaderBastionBaseURLMismatch` | critical | The main installation does not write its host | Add the base URL to `server.additional_base_urls`, and list its address |
| `QuaderBastionTokenExpiresSoon` | warning | Less than `bastion.token.warn_before` left | [Renew the token](#renew-the-token) |
| `QuaderBastionTokenRefused` | critical | Revoked, expired, or its registration deleted | Issue a token and put it into the Secret |
| `QuaderBastionFeedStale` | warning | The revocation feed lags over 30 seconds | A revoked token still reads the cache: check the connection and the main installation's load |
| `QuaderBastionMainBudgetSaturated` | warning | Its slots are used up, clients get `503 busy` | Normal while the cache is cold; check the main installation before you raise the slots under **Details** |
| `QuaderBastionAuditEventsDropped` | warning | The buffer of download events was full | Those downloads miss the audit trail; raise `bastion.audit.buffer_events` for long outages |
| `QuaderBastionCacheCorrupt` | warning | A cached object failed its check and was fetched again | Check the disk or bucket and its writers |
| `QuaderBastionHandoverFailing` | warning | Direct reads failed for 15 minutes, none succeeded | [What it needs](direct-reads.md#what-it-needs), or switch them off |
| `QuaderBastionCatalogueStale` | warning | A replica's catalogue is older than `bastion.gui.stale_after` | As for an unreachable main installation |
| `QuaderBastionCatalogueMissing` | warning | A replica holds no catalogue for 15 minutes | Its pages answer **Not available right now** ([why](web-interface.md#kept-or-lost-across-a-restart)) |
| `QuaderBastionCatalogueOverBound` | warning | The catalogue is above `bastion.gui.max_bytes` | Raise it, and `bastion.cache.max_bytes` with it |
| `QuaderBastionDocsIndexCut` | warning | The documentation search misses the packages with the largest documentation | [Raise its bound](web-interface.md#the-memory-of-the-documentation-search), or accept it |
| `QuaderBastionValkeyUnavailable` | warning | Its Valkey does not answer; silent while the next fires | Restore it; limits are per replica meanwhile |
| `QuaderBastionValkeyRefused` | critical | Its Valkey is the main installation's | Give it its own, and find why the main installation's admits it |
| `QuaderBastionTLSCertificateExpiring` | warning | A certificate it serves or trusts ends within 14 days | Check the issuer and the mounted Secret; a renewed file loads without a restart |
| `QuaderBastionTLSCertificateExpired` | critical | It has ended and is still served | Renew it at once |
| `QuaderBastionReplicasNotReady` | warning | Fewer than 2 replicas available for 5 minutes | A drain can cut clients off: find why pods are not ready |
| `QuaderBastionCallersPooled` (chart `quader`) | warning | It connects from an unlisted address | [List the address](set-up-a-bastion.md#the-addresses-a-bastion-connects-from) |
| `QuaderBastionCatalogueFailing` (chart `quader`) | warning | Packages of its web pages not updated for three hours | The workers log each `unit` with the error |
| `QuaderBastionForbiddenBehaviour` (chart `quader`) | critical | Its token did what no healthy Bastion does | [What helps](#when-a-bastion-does-what-no-bastion-does) |
| `QuaderBastionSuspicious` (chart `quader`) | warning | It takes more than its limits allow | [What helps](#it-takes-more-than-its-limits-allow) |
| `QuaderBastionAttackPassing` (chart `quader`) | warning | More is sent to it than its throughput allows | [What helps](#more-is-sent-to-it-than-its-throughput-allows) |

## When a Bastion does what no Bastion does

The main installation keeps a **sign** when something works with a Bastion's token as no healthy Bastion does. The audit log shows it as
**Sign on a Bastion opened**, and for the first four below `QuaderBastionForbiddenBehaviour` fires. The folded card says "Does what no
Bastion does"; open, it says what happened, how often and what helps. **Details** holds what was seen and expected, and the first call's
name and address.

![Two signs on the card of a Bastion, each with Acknowledge, and under them Disable and Rotate token](../shots/bastion-signs.light.webp)

| Sign | What was seen |
|---|---|
| `forbidden_call` | A call no Bastion makes: another path, method or credential |
| `token_elsewhere` | The Bastion's token used as an ordinary credential, also by hand |
| `no_handshake` | Work under a replica name that never introduced itself |
| `switched_off` | Use that goes on for three minutes of what was switched off more than five minutes ago: the Bastion, its web interface, its documentation or its direct reads |
| `over_limits` | [More than its limits allow](#it-takes-more-than-its-limits-allow); a warning |
| `over_throughput` | [More sent to it than its throughput allows](#more-is-sent-to-it-than-its-throughput-allows); a warning |

Nothing is switched off by itself. For the first four, unless somebody was testing: disable the Bastion, give it a new token, invalidate
the old one, rebuild its pods and replace the credentials used through it. **Acknowledge** a sign once you know the cause
(`endpoints:write`): the alert ends, and the next time opens it again. The two warnings also close
24 hours after the last time.

API: `GET /api/v1/bastions/{name}` lists the open signs in `signs`, and
`POST /api/v1/bastions/{name}/signs/{rule}/acknowledge` with the sign's `firstAt` as you read it, `{"firstAt": "…"}`, acknowledges one.
`409 sign_reopened`: it opened again, read it again.

### It takes more than its limits allow

Its replicas together took clearly more than twice a limit of the card: requests without a sign-in in five minutes or an hour, or
requests at the same time. `QuaderBastionSuspicious` fires, and the folded card says "Behaves unusually". Nothing is slowed or refused.

| Cause | What helps |
|---|---|
| More replicas than `bastion.replicas` says | Set it to the number that runs |
| Several restarts within an hour | Find out why; a Valkey of its own keeps the counts |
| The slots were lowered while long transfers ran | Nothing: it ends with them |
| None of these | Check that its pods run the release you installed |

### More is sent to it than its throughput allows

In ten minutes the main installation sent clearly more than twice what the card's maximum throughput allows. `QuaderBastionAttackPassing`
fires, and the folded card says "An attack passes through it". Nothing is slowed or refused.

| Cause | What helps |
|---|---|
| Broken-off downloads: they count with everything sent for them | Look at **Blocks** and the card's flood protection |
| Neither | Check that its pods run the release you installed |

## The traffic between the two sides

| Series | Where | What it says |
|---|---|---|
| `quader_bastion_forwarded_bytes_total{bastion, class}` | Main installation | Bytes sent to it, by anonymous or authenticated client |
| `quader_bastion_forwarded_requests_total{bastion, class, egress}` | Main installation | Its requests by answer, and from a `listed` or `unlisted` address |
| `quader_bastion_refused_requests_total{bastion, reason}` | Main installation | Its refused requests. `version`, `disabled`, `switched_off` and `not_served` follow an upgrade, a switch or a replica's role; a few of `method` or `path` an upgrade or a changed host. If those two go on, or at any `credential`, look at who uses its token |
| `quader_bastion_catalogue_failed_units_total{bastion}` | Main installation | Packages of its web pages not updated |
| `quader_bastion_catalogue_lists_left_out_total{bastion}` | Main installation | Lists above 16 MiB, left out of them |
| `quader_bastion_sign_open{bastion, reason, kind}` | Main installation | 1 while a [sign](#when-a-bastion-does-what-no-bastion-does) is open; `reason` names it |
| `quader_http_requests_shed_total{reason="work_share"}` | Main installation | Catalogue reads refused above one Bastion's share of a replica's memory; it retries. If it stays, look at who uses its token |
| `quader_bastion_fill_bytes_total{source, class}` | Bastion | Bytes that filled the cache from `main` or `store` |
| `quader_bastion_bytes_served_total{source}` | Bastion | Bytes sent to clients from `cache` or `main` |
| `quader_bastion_throughput_wait_seconds_total{class}` | Bastion | Seconds downloads waited: one a second per download, it sets the pace |
| `quader_bastion_throughput_refused_total{class, reason}` | Bastion | Downloads refused at the cap (`busy`) or for a used-up hour (`hour`) |
| `quader_bastion_cache_no_room_total{area}` | Bastion | Files not kept: rising for long, the cache churns; raise `bastion.cache.max_bytes` |
| `quader_bastion_cache_errors_total{op="spool"}` | Bastion | Files not kept for want of temporary storage; raise `bastion.cache.spool_max_bytes` |

Its bandwidth: `sum by (class) (rate(quader_bastion_forwarded_bytes_total{bastion="partners"}[5m]))` *(example)*.

## Renew the token

A declared token is rotated through its Secret ([Declare the Bastion in the values](set-up-a-bastion.md#declare-the-bastion-in-the-values)).
A token issued on the screen is renewed with an overlap:

1. Before it expires, choose **Rotate token** in the card's section **Tokens**. The new token works beside the old one.
2. Put it into the Bastion's Secret (`secrets.mainToken`). Kubernetes takes up to a minute to update the mount; every replica reads it
   within `bastion.main.token_reload_interval` of that, without a restart.
3. Under **Tokens** each of two valid tokens says how many replicas use it. Wait until the old one says
   **No replica uses it**. A replica that is down is counted as without contact, with the time: give it the new token too, or
   make sure that it is gone for good.
4. Choose **Invalidate** on the old token. The question names the replicas that still use it and those without contact since they did.

Once less than `bastion.token.warn_before` is left, the Bastion logs a warning daily.

The signing key (`secrets.signingKey`) needs no renewal. If it leaked, put a new one into its Secret and restart the pods; the cache
starts empty once.

## Disable or delete a Bastion

**Disable…** in the card's head stops the Bastion within seconds, over its connection; nothing is deleted and its token keeps working.
**Soft** lets running downloads finish, **Hard** cuts them. On the command line:

```shell
quader admin bastion disable partners            # example; soft
quader admin bastion disable partners --hard
quader admin bastion enable partners
```

While disabled it answers every new request `503` with `Retry-After`, a short outage to clients and search engines. Its
pods and its cache stay. The head says **Disabling** while downloads run, **Disabled** once every replica confirmed, or
**Disable not confirmed** when a replica has not confirmed 15 seconds after the disable. **Replicas** names it. Cut off,
it serves its cache for the grace period and applies the disable at its next contact. Look for its pod in the Bastion's cluster:
if it runs, restore its network or delete it; if it is gone, nothing serves. The state stays until the deployment runs its full number
of replicas (with autoscaling, the maximum), or until you enable or delete the Bastion. A disable survives a restore to an earlier point.
**Enable** reverses it.

If it may have been taken over, also **Invalidate** its tokens (a declared one: put a new value into its Secret and roll out) and
stop its deployment: a Bastion that ignores the disable serves what it holds.

**Delete** asks for the name, removes the registration and revokes its tokens; take a declared one out of the values first. A later use of
one is refused and audited as **Token rejected**, at most once an hour, for 90 days by default
([`auth.tokens.retention_after_end`](../reference/configuration.md#auth)). Then
`helm uninstall` the Bastion and remove its address from `server.additional_base_urls`.
