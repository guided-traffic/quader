{{/*
Name of the chart (app.kubernetes.io/name).
*/}}
{{- define "quader-docs.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 50 | trimSuffix "-" -}}
{{- end -}}

{{/*
<fullname>: the release name, or <release>-quader-docs when the release name does not contain the chart name; fullnameOverride
wins. Cut at 50 characters so that <fullname>-legal and <fullname>-tls stay valid DNS labels.
*/}}
{{- define "quader-docs.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 50 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 50 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 50 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "quader-docs.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/* The selector labels of the pods. Selector labels are immutable. */}}
{{- define "quader-docs.selectorLabels" -}}
app.kubernetes.io/name: {{ include "quader-docs.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: docs
{{- end -}}

{{/* Labels on every object. Argument: dict "root" . "component" "docs". */}}
{{- define "quader-docs.labels" -}}
app.kubernetes.io/name: {{ include "quader-docs.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
app.kubernetes.io/version: {{ .root.Chart.AppVersion | replace "+" "_" | quote }}
app.kubernetes.io/managed-by: {{ .root.Release.Service }}
helm.sh/chart: {{ include "quader-docs.chart" .root }}
{{- with .root.Values.commonLabels }}
{{ toYaml . }}
{{- end }}
{{- end -}}

{{/* Annotations on every object. Argument: the root context. */}}
{{- define "quader-docs.commonAnnotations" -}}
{{- with .Values.commonAnnotations }}
{{ toYaml . }}
{{- end }}
{{- end -}}

{{/* The image reference: the tag names the version, the digest, when set, decides what is pulled (R-HA-047). */}}
{{- define "quader-docs.image" -}}
{{- $registry := default .Values.image.registry .Values.global.imageRegistry -}}
{{- $repo := .Values.image.repository -}}
{{- $ref := ternary (printf "%s/%s" $registry $repo) $repo (ne $registry "") -}}
{{- printf "%s:%s" $ref (default .Chart.AppVersion .Values.image.tag) -}}
{{- with .Values.image.digest }}@{{ . }}{{ end -}}
{{- end -}}

{{/* The Secret of the pods' pair: tls.existingSecret, or <fullname>-tls, which cert-manager writes. */}}
{{- define "quader-docs.tlsSecretName" -}}
{{- default (printf "%s-tls" (include "quader-docs.fullname" .)) .Values.tls.existingSecret -}}
{{- end -}}

{{/* The name of the site's port: https with TLS, http without. */}}
{{- define "quader-docs.portName" -}}
{{- ternary "https" "http" .Values.tls.enabled -}}
{{- end -}}

{{/* The hosts of the edge: ingress.hosts, or gateway.hostnames where the Ingress is off and they are set. */}}
{{- define "quader-docs.hosts" -}}
{{- $hosts := .Values.ingress.hosts -}}
{{- if and .Values.gateway.enabled .Values.gateway.hostnames (not .Values.ingress.enabled) -}}
{{- $hosts = .Values.gateway.hostnames -}}
{{- end -}}
{{- toJson $hosts -}}
{{- end -}}

{{/* The site's public address: site.url, or https://<the first host><basePath>; empty without a host. */}}
{{- define "quader-docs.url" -}}
{{- $hosts := include "quader-docs.hosts" . | fromJsonArray -}}
{{- if .Values.site.url -}}
{{- .Values.site.url -}}
{{- else if $hosts -}}
{{- printf "https://%s%s" (first $hosts) .Values.site.basePath -}}
{{- end -}}
{{- end -}}

{{/* The ConfigMap of the legal texts, rendered only with a text; the pods' checksum follows it. */}}
{{- define "quader-docs.legalData" -}}
{{- with .Values.legal.imprint }}
imprint.md: {{ . | quote }}
{{- end }}
{{- with .Values.legal.privacy }}
privacy.md: {{ . | quote }}
{{- end }}
{{- end -}}

{{/*
The checks a render must pass before anything is created: a host for the edge, a peer for the site's port in the network policy
(an empty "from" would admit everyone), an issuer for the Certificate, a CA for the Gateway's policy, and a base path with its
slashes.
*/}}
{{- define "quader-docs.validate" -}}
{{- if and (or .Values.ingress.enabled .Values.gateway.enabled) (not (include "quader-docs.hosts" . | fromJsonArray)) -}}
{{- fail "quader-docs: ingress.hosts (or gateway.hostnames) is required while ingress.enabled or gateway.enabled" -}}
{{- end -}}
{{- if and .Values.networkPolicy.enabled (not .Values.networkPolicy.ingress.site.from) -}}
{{- fail "quader-docs: networkPolicy.ingress.site.from is required while networkPolicy.enabled: the ingress controller's or the Gateway's pods (an empty from admits everyone)" -}}
{{- end -}}
{{- if and .Values.tls.enabled .Values.tls.certManager.enabled (not .Values.tls.existingSecret) (not .Values.tls.certManager.issuerRef.name) -}}
{{- fail "quader-docs: tls.certManager.issuerRef.name is required while tls.certManager.enabled and tls.existingSecret is empty" -}}
{{- end -}}
{{- if and .Values.tls.enabled (not .Values.tls.certManager.enabled) (not .Values.tls.existingSecret) -}}
{{- fail "quader-docs: tls.existingSecret is required while tls.enabled and tls.certManager.enabled is false" -}}
{{- end -}}
{{- if and .Values.gateway.enabled (not .Values.gateway.parentRefs) -}}
{{- fail "quader-docs: gateway.parentRefs is required while gateway.enabled" -}}
{{- end -}}
{{- if and .Values.gateway.backendTLSPolicy.enabled (not .Values.gateway.backendTLSPolicy.caConfigMapName) -}}
{{- fail "quader-docs: gateway.backendTLSPolicy.caConfigMapName is required while gateway.backendTLSPolicy.enabled" -}}
{{- end -}}
{{- if not (regexMatch "^/([a-z0-9-]+/)*$" .Values.site.basePath) -}}
{{- fail "quader-docs: site.basePath is an absolute path of lower-case words with a trailing slash, example /docs/" -}}
{{- end -}}
{{- end -}}
