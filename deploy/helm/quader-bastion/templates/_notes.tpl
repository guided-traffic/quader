{{/* The text of NOTES.txt, a template of its own so that a test can render it. Argument: the root context. */}}
{{- define "quader-bastion.notes" -}}
{{- $fullname := include "quader-bastion.fullname" . -}}
Bastion {{ $fullname }} is installed as release {{ .Release.Name }} in namespace {{ .Release.Namespace }}.

  public URL      {{ dig "server" "base_url" "" .Values.config }}
  main endpoint   {{ dig "bastion" "main" "url" "" .Values.config }}
  cache           {{ dig "bastion" "cache" "backend" "volume" .Values.config }}{{ if eq (include "quader-bastion.workloadKind" .) "StatefulSet" }} (persistent volume per pod){{ end }}, {{ if .Values.secrets.cacheKey.existingSecret }}encrypted (secrets.cacheKey){{ else }}plain (no secrets.cacheKey){{ end }}
  replicas        {{ include "quader-bastion.replicas" . }}{{ if .Values.autoscaling.enabled }} at most (autoscaling){{ end }}
{{- $n := include "quader-bastion.replicas" . | int }}
  Valkey          {{ if include "quader-bastion.valkeyOn" . }}{{ dig "valkey" "mode" "none" .Values.config }}; the replicas share their limits and blocks{{ else if eq $n 1 }}none; the one replica holds every figure{{ else }}none; each of the {{ $n }} replicas holds {{ if eq $n 2 }}half{{ else }}1/{{ $n }}{{ end }} of every figure, and a block holds on the replica that set it{{ end }}

The Bastion serves a read only after the main installation has said that the caller may read it. Register it at the main
installation and issue its token there first (the registration's base URL must equal config.server.base_url); the token
goes into the Secret {{ .Values.secrets.mainToken.existingSecret }}, key {{ .Values.secrets.mainToken.key }}, which this chart never creates. A
replaced token is picked up within config.bastion.main.token_reload_interval without a restart.

Every record a replica serves from is signed with the key of the Secret {{ .Values.secrets.signingKey.existingSecret }}, key {{ .Values.secrets.signingKey.key }}, which this chart never creates either.
{{- if include "quader-bastion.valkeyOn" . }}

The Valkey must be the Bastion's own. A Valkey that carries the main installation's mark is refused: the replicas count per
replica and log an error, quader_bastion_shared_state{state="refused"} is 1 and QuaderBastionValkeyRefused fires (metrics.prometheusRule).
{{- end }}
{{- if .Values.ingress.enabled }}

The Ingress carries annotations of HAProxy Ingress (haproxy-ingress.github.io/…) for the edge limit
{{- if .Values.cacheVolume.routeByPath }} and for routing by path{{ end }}. Any other ingress controller ignores them: the Bastion's own limits and
blocking (set in its registration at the main installation) still hold, the coarse limit in front of them does not{{ if .Values.cacheVolume.routeByPath }}, and
a replica fills its own copy of every path{{ end }}. HAProxy Ingress counts per TCP peer address: behind a load balancer that does not preserve the
client address, every caller shares one budget (set the controller's proxy protocol option, or turn edgeLimit.enabled off).
{{- end }}
{{- if not .Values.tls.enabled }}

Warning: tls.enabled is false. The Bastion's listeners, its probes and its scrape endpoint run plain HTTP inside the cluster.
{{- end }}
{{- if not .Values.networkPolicy.enabled }}

Warning: networkPolicy.enabled is false. Every pod reaches the Bastion pods' https and ops ports directly, not only through the Ingress.
{{- end }}
{{- end -}}
