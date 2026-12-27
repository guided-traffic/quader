{{/*
The alerts of the PrometheusRule (R-BAS-041) as a YAML list, before disabledAlerts is applied. Names are
stable. Thresholds come from gauges of the Bastion (quader_bastion_token_warn_before_seconds,
quader_bastion_grace_period_seconds, quader_bastion_answer_period_seconds), never from chart values
(R-HA-045's rule).

Every selector is scoped to this release (namespace and the ops Service), because one Prometheus can
scrape several Bastions and a min() or max() over all of them would blend their states. The series carry
those labels when they are scraped through the ServiceMonitor of this chart.

QuaderBastionMainUnreachable fires when no replica reaches the main installation (max of the gauge is 0);
the single-replica alert covers the other case, some replicas reaching it and some not. The sketch of the
spec page used min() for "every replica", which fires on one replica.
*/}}
{{- define "quader-bastion.rules.all" -}}
{{- $fullname := include "quader-bastion.fullname" . -}}
{{- $s := printf "namespace=%q,service=%q" .Release.Namespace (printf "%s-ops" $fullname) -}}
{{- $replicas := "" -}}
{{- if eq (include "quader-bastion.workloadKind" .) "StatefulSet" -}}
{{- $replicas = printf "min(kube_statefulset_status_replicas_ready{namespace=%q,statefulset=%q}) < 2" .Release.Namespace $fullname -}}
{{- else -}}
{{- $replicas = printf "min(kube_deployment_status_replicas_available{namespace=%q,deployment=%q}) < 2" .Release.Namespace $fullname -}}
{{- end -}}
- alert: QuaderBastionInterfaceMismatch
  expr: max(quader_bastion_interface_mismatch{ {{ $s }} }) == 1
  for: 1m
  labels:
    severity: critical
  annotations:
    summary: The Bastion and the main installation speak different interface versions.
    description: The Bastion serves nothing it cannot verify with the main installation. Upgrade the side that is behind (R-BAS-028).
- alert: QuaderBastionMainUnreachable
  expr: max(quader_bastion_main_reachable{ {{ $s }} }) == 0
  for: 2m
  labels:
    severity: critical
  annotations:
    summary: No Bastion replica reaches the main installation.
    description: Callers are served from answers within the grace period and get 503 afterwards (R-BAS-027).
- alert: QuaderBastionMainUnreachableSingleReplica
  expr: min(quader_bastion_main_reachable{ {{ $s }} }) == 0 and max(quader_bastion_main_reachable{ {{ $s }} }) == 1
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: Some Bastion replicas do not reach the main installation while others do.
    description: A network path, a NetworkPolicy or one node is the likely cause.
- alert: QuaderBastionGraceExhausted
  expr: time() - min(quader_bastion_main_unreachable_since_timestamp_seconds{ {{ $s }} } > 0) > max(quader_bastion_answer_period_seconds{ {{ $s }} } + quader_bastion_grace_period_seconds{ {{ $s }} })
  labels:
    severity: critical
  annotations:
    summary: The main installation has been unreachable longer than the answer period plus the grace period.
    description: The Bastion refuses every request with 503 until the main installation is reachable again (R-BAS-027).
- alert: QuaderBastionBaseURLMismatch
  expr: max(quader_bastion_base_url_mismatch{ {{ $s }} }) == 1
  for: 1m
  labels:
    severity: critical
  annotations:
    summary: config.server.base_url differs from the base URL the main installation registered for this Bastion.
    description: Correct config.server.base_url or the registration (R-BAS-010).
- alert: QuaderBastionTokenExpiresSoon
  expr: min(quader_bastion_token_remaining_seconds{ {{ $s }} }) < max(quader_bastion_token_warn_before_seconds{ {{ $s }} })
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: The Bastion token expires within the warning period.
    description: Issue a second token at the main installation and replace the token Secret (R-BAS-006).
- alert: QuaderBastionTokenRefused
  expr: max(quader_bastion_main_token_refused{ {{ $s }} }) == 1
  for: 1m
  labels:
    severity: critical
  annotations:
    summary: The main installation refuses the Bastion token.
    description: The token was revoked or expired. Replace the token Secret (R-BAS-006).
- alert: QuaderBastionFeedStale
  expr: max(quader_bastion_feed_lag_seconds{ {{ $s }} }) > 30
  for: 2m
  labels:
    severity: warning
  annotations:
    summary: The revocation feed lags more than 30 seconds behind the main installation.
    description: A revocation at the main installation reaches the Bastion late (R-BAS-026).
- alert: QuaderBastionMainBudgetSaturated
  expr: sum(rate(quader_bastion_main_budget_exhausted_total{ {{ $s }} }[5m])) > 0
  for: 10m
  labels:
    severity: warning
  annotations:
    summary: The concurrency budget towards the main installation is exhausted.
    description: Requests are answered 503 busy. Raise the Bastion's slots (limits.slots.maxConcurrent of its registration at the main installation) or find the traffic (R-BAS-025).
- alert: QuaderBastionAuditEventsDropped
  expr: increase(quader_bastion_audit_events_dropped_total{ {{ $s }} }[15m]) > 0
  labels:
    severity: warning
  annotations:
    summary: Download events were dropped before they reached the main installation's audit.
    description: The audit buffer was full (R-BAS-039, H-391).
- alert: QuaderBastionCacheCorrupt
  expr: increase(quader_bastion_cache_corrupt_total{ {{ $s }} }[1h]) > 0
  labels:
    severity: warning
  annotations:
    summary: Cached content failed its integrity check.
    description: The object and its entries were deleted and fetched again (R-BAS-032). Check the cache volume or bucket.
- alert: QuaderBastionHandoverFailing
  expr: (sum(increase(quader_bastion_handovers_total{ {{ $s }},outcome=~"fallback|continued|refused" }[15m])) > 0) and (sum(increase(quader_bastion_handovers_total{ {{ $s }},outcome="read" }[15m])) == 0)
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: Handovers fail and the Bastion reads none from the object store.
    description: The bytes come through the main installation instead (R-BAS-075). Check that the Bastion's network reaches each connection's public address and that trustedCA vouches for it, or switch the registration's handover off.
- alert: QuaderBastionCatalogueStale
  expr: (time() - quader_bastion_catalogue_confirmed_timestamp_seconds{ {{ $s }} } > on(namespace, service, pod) quader_bastion_catalogue_stale_after_seconds{ {{ $s }} }) and on(namespace, service, pod) (quader_bastion_catalogue_confirmed_timestamp_seconds{ {{ $s }} } > 0) and on(namespace, service, pod) (quader_bastion_gui_enabled{ {{ $s }} } == 1)
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: A Bastion replica's web interface shows information older than config.bastion.gui.stale_after.
    description: The replica has not confirmed the public catalogue since; its pages say how old they are and serve on, and a level lowered at the main installation stays visible on them until the next confirmation (R-BAS-111, H-2319). Check the connection to the main installation and its catalogue routes.
- alert: QuaderBastionCatalogueMissing
  expr: (quader_bastion_catalogue_confirmed_timestamp_seconds{ {{ $s }} } == 0) and on(namespace, service, pod) (quader_bastion_gui_enabled{ {{ $s }} } == 1)
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: A Bastion replica's web interface is on and the replica holds no state of the public catalogue.
    description: Its pages answer 503 not_ready until its first sync completes. A replica without a bucket or a persistent volume loses the catalogue at a restart and needs the main installation to get it back (R-BAS-111, H-2318).
- alert: QuaderBastionCatalogueOverBound
  expr: max(quader_bastion_catalogue_bytes{ {{ $s }} }) > max(quader_bastion_catalogue_max_bytes{ {{ $s }} })
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: The public catalogue holds more than its share of the cache, config.bastion.gui.max_bytes.
    description: The catalogue is kept whole and nothing is evicted for it, so the cache may hold more than config.bastion.cache.max_bytes (R-BAS-110, H-2317). Raise config.bastion.gui.max_bytes, and config.bastion.cache.max_bytes with it.
- alert: QuaderBastionDocsIndexCut
  expr: max(quader_bastion_catalogue_docs_index_left_out{ {{ $s }} }) > 0
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: The documentation search of the public web interface misses packages.
    description: A Bastion replica left the packages with the largest documentation out of its index, which is at its bound, config.bastion.gui.docs_index_max_bytes (R-BAS-125); quader_bastion_catalogue_docs_index_left_out counts them, and their own pages keep their documentation. Raise the bound, and the memory limit of the pod with it.
{{- if include "quader-bastion.valkeyOn" . }}
- alert: QuaderBastionValkeyUnavailable
  expr: max(quader_valkey_available{ {{ $s }} }) == 0 unless max(quader_bastion_shared_state{ {{ $s }},state="refused" }) == 1
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: No Bastion replica reaches Valkey.
    description: Blocks, counters and answers work per replica at the divided limits until it is back (R-BAS-034).
- alert: QuaderBastionValkeyRefused
  expr: max(quader_bastion_shared_state{ {{ $s }},state="refused" }) == 1
  for: 1m
  labels:
    severity: critical
  annotations:
    summary: The Bastion's Valkey carries the main installation's mark, and the Bastion does not use it.
    description: The replicas count their limits per replica. The Bastion reaches the main installation's Valkey, which its network policy should prevent; give the Bastion a Valkey of its own and roll it out (R-BAS-136).
{{- end }}
- alert: QuaderBastionTLSCertificateExpiring
  expr: min by (kind, listener, name) (quader_tls_certificate_expiry_timestamp_seconds{ {{ $s }} }) - time() < 14 * 86400 > 0
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: A TLS certificate {{ "{{ $labels.name }}" }} ({{ "{{ $labels.kind }}" }}) ends within 14 days.
    description: Its renewal has not reached the file; Quader loads a renewed certificate without a restart (R-ARCH-035), and serves this one past its end, which verifying clients refuse (H-66). Check that cert-manager renews the Certificate (kubectl describe certificate) and that the Secret is mounted; quader_tls_reload_errors_total counts a renewal that did not load.
- alert: QuaderBastionTLSCertificateExpired
  expr: min by (kind, listener, name) (quader_tls_certificate_expiry_timestamp_seconds{ {{ $s }} }) - time() < 0
  labels:
    severity: critical
  annotations:
    summary: A TLS certificate {{ "{{ $labels.name }}" }} ({{ "{{ $labels.kind }}" }}) has ended and is still served.
    description: Clients that verify the certificate refuse every connection it serves (H-66). Renew it at once (kubectl describe certificate, the issuer's state); Quader loads the new one without a restart (R-ARCH-035).
- alert: QuaderBastionReplicasNotReady
  expr: {{ $replicas }}
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: Fewer than two Bastion replicas are ready.
    description: Needs kube-state-metrics. The Bastion is meant to run at least two replicas spread across nodes (R-BAS-043).
{{- end -}}

{{/* The names of every alert the chart can render, for the check of disabledAlerts. */}}
{{- define "quader-bastion.rules.names" -}}
{{- toJson (list "QuaderBastionInterfaceMismatch" "QuaderBastionMainUnreachable" "QuaderBastionMainUnreachableSingleReplica" "QuaderBastionGraceExhausted" "QuaderBastionBaseURLMismatch" "QuaderBastionTokenExpiresSoon" "QuaderBastionTokenRefused" "QuaderBastionFeedStale" "QuaderBastionMainBudgetSaturated" "QuaderBastionAuditEventsDropped" "QuaderBastionCacheCorrupt" "QuaderBastionHandoverFailing" "QuaderBastionCatalogueStale" "QuaderBastionCatalogueMissing" "QuaderBastionCatalogueOverBound" "QuaderBastionDocsIndexCut" "QuaderBastionValkeyUnavailable" "QuaderBastionValkeyRefused" "QuaderBastionTLSCertificateExpiring" "QuaderBastionTLSCertificateExpired" "QuaderBastionReplicasNotReady") -}}
{{- end -}}
