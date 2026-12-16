{{/*
The docs search (agent.md R-AGENT-019, Q-AGENT-39): the subchart quader-docs-search under the alias docsSearch renders the pod; this
file names its Service for Quader's configuration and checks what the subchart cannot see.
*/}}

{{/* "true" while the release renders the docs search. Argument: the root context. */}}
{{- define "quader.docsSearchOn" -}}
{{- if .Values.docsSearch.enabled -}}true{{- end -}}
{{- end -}}

{{/* The subchart's <fullname>, built as quader-docs-search.fullname builds it from the subchart's values. Argument: the root context. */}}
{{- define "quader.docsSearchFullname" -}}
{{- $v := .Values.docsSearch -}}
{{- if $v.fullnameOverride -}}
{{- $v.fullnameOverride | trunc 50 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default "quader-docs-search" $v.nameOverride | trunc 50 | trimSuffix "-" -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 50 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 50 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/* The MCP endpoint of the docs search, agent.docs_search_url (R-AGENT-020): its Service's name, which its certificate carries. */}}
{{- define "quader.docsSearchURL" -}}
{{- printf "https://%s.%s.svc:%v/mcp" (include "quader.docsSearchFullname" .) .Release.Namespace (dig "service" "port" 8443 .Values.docsSearch) -}}
{{- end -}}

{{/* The key of the configuration file the chart manages for the docs search, set on the dict "managed" of quader.config. Argument: dict "root" . "managed" <the managed dict>. */}}
{{- define "quader.docsSearchManagedConfig" -}}
{{- if include "quader.docsSearchOn" .root -}}
{{- $agent := get .managed "agent" | default (dict) -}}
{{- $_ := set $agent "docs_search_url" (include "quader.docsSearchURL" .root) -}}
{{- $_ := set .managed "agent" $agent -}}
{{- end -}}
{{- end -}}

{{/*
The checks of docsSearch.enabled: the address is https (Q-AGENT-29: a query says what a user works on), Quader can verify the pod's
certificate (Q-AGENT-40: the outbound client trusts the system roots and trustedCA), and config.agent.docs_search_url is the chart's.
*/}}
{{- define "quader.validateDocsSearch" -}}
{{- if include "quader.docsSearchOn" . -}}
{{- $v := .Values -}}
{{- if not (dig "tls" "enabled" true $v.docsSearch) -}}
{{- fail "quader: docsSearch.tls.enabled is false: Quader reaches the docs search over https only (Q-AGENT-29); keep it true" -}}
{{- end -}}
{{- if not (or $v.trustedCA.existingSecret $v.trustedCA.existingConfigMap) -}}
{{- fail "quader: docsSearch.enabled needs trustedCA: Quader verifies the docs search's certificate with the system roots and trustedCA, so trustedCA.existingSecret or trustedCA.existingConfigMap must hold the CA of docsSearch.tls.certManager.issuerRef (example: the ConfigMap a trust-manager Bundle writes)" -}}
{{- end -}}
{{- if hasKey ($v.config.agent | default dict) "docs_search_url" -}}
{{- fail "quader: config.agent.docs_search_url is managed by the chart while docsSearch.enabled: it is the docs search's Service" -}}
{{- end -}}
{{- end -}}
{{- end -}}
