{{/*
The pod pieces the Deployments of every role share.
*/}}

{{/* Probes (R-HA-034). Argument: the root context. */}}
{{- define "quader.probes" -}}
{{- range $name := list "startup" "liveness" "readiness" }}
{{- $p := get $.Values.probes $name }}
{{- if $p.enabled }}
{{ $name }}Probe:
  {{- if $p.custom }}
  {{- toYaml $p.custom | nindent 2 }}
  {{- else }}
  httpGet:
    path: {{ $p.path }}
    port: ops
    {{- if $.Values.tls.enabled }}
    scheme: HTTPS
    {{- end }}
  periodSeconds: {{ $p.periodSeconds }}
  timeoutSeconds: {{ $p.timeoutSeconds }}
  failureThreshold: {{ $p.failureThreshold }}
  {{- if eq $name "readiness" }}
  successThreshold: {{ $p.successThreshold }}
  {{- end }}
  {{- end }}
{{- end }}
{{- end }}
{{- end -}}

{{/*
Topology spread (R-HA-032): zone (ScheduleAnyway) and host (DoNotSchedule). Both honour node
taints, so a cordoned node does not count as a domain and the replacement of an evicted pod can
schedule (R-HA-059), and both compute the skew per ReplicaSet (matchLabelKeys), so a rollout does
not pile new pods onto the nodes the old ones leave. Non-empty topologySpreadConstraints replace
the generated ones and carry their own labelSelector. Argument: dict "root" . "role" "r" <the
Deployment's effective values> "pool" "".
*/}}
{{- define "quader.topologySpread" -}}
{{- $r := .r -}}
{{- if $r.topologySpreadConstraints }}
topologySpreadConstraints:
{{- toYaml $r.topologySpreadConstraints | nindent 2 }}
{{- else if $r.topologySpread.enabled }}
topologySpreadConstraints:
{{- range $key, $c := dict "topology.kubernetes.io/zone" $r.topologySpread.zone "kubernetes.io/hostname" $r.topologySpread.host }}
  - topologyKey: {{ $key }}
    maxSkew: {{ $c.maxSkew }}
    whenUnsatisfiable: {{ $c.whenUnsatisfiable }}
    nodeTaintsPolicy: {{ $r.topologySpread.nodeTaintsPolicy }}
    matchLabelKeys:
      - pod-template-hash
    labelSelector:
      matchLabels:
        {{- include "quader.selectorLabels" (dict "root" $.root "component" $.role "pool" ($.pool | default "")) | nindent 8 }}
{{- end }}
{{- end }}
{{- end -}}

{{/* The environment variables the chart sets (R-HA-030). */}}
{{- define "quader.podEnv" -}}
- name: QUADER_POD_NAME
  valueFrom:
    fieldRef:
      fieldPath: metadata.name
- name: QUADER_POD_NAMESPACE
  valueFrom:
    fieldRef:
      fieldPath: metadata.namespace
- name: QUADER_NODE_NAME
  valueFrom:
    fieldRef:
      fieldPath: spec.nodeName
{{- end -}}

{{/*
An extension value rendered with tpl, so that it may name values and the release (R-HA-046): extraEnv, extraEnvFrom, extraVolumes,
extraVolumeMounts, initContainers, sidecars, lifecycle and the Jobs' own. Argument: dict "root" . "value" <list or map>. Returns
YAML, or nothing for an empty value.
*/}}
{{- define "quader.extension" -}}
{{- if .value -}}
{{- tpl (toYaml .value) .root -}}
{{- end -}}
{{- end -}}

{{/*
The extension containers of a Deployment of api, packages or worker (R-HA-046), as YAML {init, containers}: init is initContainers,
then the entries of sidecars with restartPolicy: Always (Kubernetes native sidecars, which start before Quader and run beside it);
containers is the other entries of sidecars, which run beside Quader as plain containers. Each runs under securityContext, Quader's
own, with the entry's securityContext over it key by key, so the pod stays within the restricted Pod Security Standard unless an
entry loosens its own (R-HA-033). Argument: the root context.
*/}}
{{- define "quader.extensionContainers" -}}
{{- $root := . -}}
{{- $init := list -}}
{{- $containers := list -}}
{{- $inits := include "quader.extension" (dict "root" . "value" .Values.initContainers) | fromYamlArray -}}
{{- $sidecars := include "quader.extension" (dict "root" . "value" .Values.sidecars) | fromYamlArray -}}
{{- range $i, $c := concat $inits $sidecars -}}
{{- $_ := set $c "securityContext" (mergeOverwrite (deepCopy $root.Values.securityContext) (dig "securityContext" (dict) $c)) -}}
{{- if or (lt $i (len $inits)) (eq (toString (dig "restartPolicy" "" $c)) "Always") -}}
{{- $init = append $init $c -}}
{{- else -}}
{{- $containers = append $containers $c -}}
{{- end -}}
{{- end -}}
{{- dict "init" $init "containers" $containers | toYaml -}}
{{- end -}}

{{/*
The seconds a preStop sleep of lifecycle (R-HA-046) holds the Quader container before its SIGTERM; 0 without one. The grace period
counts from the hook's start, so the chart subtracts it from the grace period it passes to the process (R-HA-011). A preStop of
another kind (httpGet) takes a time the chart cannot know. Argument: the root context.
*/}}
{{- define "quader.preStopSleep" -}}
{{- $l := include "quader.extension" (dict "root" . "value" .Values.lifecycle) | fromYaml -}}
{{- int64 (dig "preStop" "sleep" "seconds" 0 ($l | default dict)) -}}
{{- end -}}
