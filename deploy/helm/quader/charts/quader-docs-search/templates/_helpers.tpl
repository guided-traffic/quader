{{/*
Name of the chart (app.kubernetes.io/name). Not .Chart.Name: as the subchart of the chart quader, its alias docsSearch is the chart's
name there, which is no DNS label.
*/}}
{{- define "quader-docs-search.name" -}}
{{- default "quader-docs-search" .Values.nameOverride | trunc 50 | trimSuffix "-" -}}
{{- end -}}

{{/*
<fullname>: the release name, or <release>-<name> when the release name does not contain the name; fullnameOverride wins. Cut at 50
characters so that <fullname>-tls stays a valid DNS label. The chart quader builds the same name in quader.docsSearchFullname.
*/}}
{{- define "quader-docs-search.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 50 | trimSuffix "-" -}}
{{- else -}}
{{- $name := include "quader-docs-search.name" . -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 50 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 50 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "quader-docs-search.chart" -}}
{{- printf "quader-docs-search-%s" .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/* The selector labels of the pods. Selector labels are immutable. */}}
{{- define "quader-docs-search.selectorLabels" -}}
app.kubernetes.io/name: {{ include "quader-docs-search.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: docs-search
{{- end -}}

{{/* Labels on every object. Argument: dict "root" . "component" "docs-search". */}}
{{- define "quader-docs-search.labels" -}}
app.kubernetes.io/name: {{ include "quader-docs-search.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | replace "+" "_" | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
helm.sh/chart: {{ include "quader-docs-search.chart" .root }}
{{- with .root.Values.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end -}}

{{/* Annotations on every object. Argument: the root context. */}}
{{- define "quader-docs-search.commonAnnotations" -}}
{{- with .Values.commonAnnotations }}
{{ toYaml . }}
{{- end }}
{{- end -}}

{{/* An image reference: the tag names the version, the digest, when set, decides what is pulled (R-HA-047). Argument: dict "root" . "image" <image.* or postgres.image.*>. */}}
{{- define "quader-docs-search.image" -}}
{{- $registry := default .image.registry .root.Values.global.imageRegistry -}}
{{- $ref := ternary (printf "%s/%s" $registry .image.repository) .image.repository (ne $registry "") -}}
{{- printf "%s:%s" $ref (default .root.Chart.AppVersion .image.tag) -}}
{{- with .image.digest }}@{{ . }}{{ end -}}
{{- end -}}

{{/* The Secret of the pod's pair: tls.existingSecret, or <fullname>-tls, which cert-manager writes. */}}
{{- define "quader-docs-search.tlsSecretName" -}}
{{- default (printf "%s-tls" (include "quader-docs-search.fullname" .)) .Values.tls.existingSecret -}}
{{- end -}}

{{/* The name of the search's port: https with TLS, http without. */}}
{{- define "quader-docs-search.portName" -}}
{{- ternary "https" "http" .Values.tls.enabled -}}
{{- end -}}

{{/* The paths the containers share and read. */}}
{{- define "quader-docs-search.socketDir" -}}/run/postgresql{{- end -}}
{{- define "quader-docs-search.dataDir" -}}/var/lib/quader-docs-search{{- end -}}

{{/*
The checks a render must pass before anything is created: a peer for the search's port in the network policy (an empty "from" would
admit everyone), an issuer for the Certificate.
*/}}
{{- define "quader-docs-search.validate" -}}
{{- if and .Values.networkPolicy.enabled (not .Values.networkPolicy.ingress.search.from) -}}
{{- fail "quader-docs-search: networkPolicy.ingress.search.from is required while networkPolicy.enabled: who searches, such as Quader's api pods or an ingress controller (an empty from admits everyone)" -}}
{{- end -}}
{{- if and .Values.tls.enabled .Values.tls.certManager.enabled (not .Values.tls.existingSecret) (not .Values.tls.certManager.issuerRef.name) -}}
{{- fail "quader-docs-search: tls.certManager.issuerRef.name is required while tls.certManager.enabled and tls.existingSecret is empty" -}}
{{- end -}}
{{- if and .Values.tls.enabled (not .Values.tls.certManager.enabled) (not .Values.tls.existingSecret) -}}
{{- fail "quader-docs-search: tls.existingSecret is required while tls.enabled and tls.certManager.enabled is false" -}}
{{- end -}}
{{- end -}}
