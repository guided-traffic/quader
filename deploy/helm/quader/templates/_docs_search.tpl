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

{{/* The key of the docs search's TLS Secret that holds its CA (docsSearch.tls.caKey), empty when the system roots verify it. */}}
{{- define "quader.docsSearchCAKey" -}}
{{- if include "quader.docsSearchOn" . -}}
{{- dig "tls" "caKey" "ca.crt" .Values.docsSearch -}}
{{- end -}}
{{- end -}}

{{/*
The mount of the docs search's CA, in the shape of quader.secretMounts: the one key caKey of the search's TLS Secret (the
Certificate's <fullname>-tls, or docsSearch.tls.existingSecret), never its tls.key. The replicas get it (quader.secretMounts, scope
runtime): each that serves a listener reads agent.docs_search_ca_file at its start. No Job does, and the migration Job runs before the
Certificate has written the Secret. Argument: the root context.
*/}}
{{- define "quader.docsSearchCAMounts" -}}
{{- $out := list -}}
{{- with include "quader.docsSearchCAKey" . -}}
{{- $secret := dig "tls" "existingSecret" "" $.Values.docsSearch | default (printf "%s-tls" (include "quader.docsSearchFullname" $)) -}}
{{- $out = append $out (dict "name" "docs-search-ca" "secret" $secret "path" "/var/run/secrets/quader/docs-search-ca" "items" (list (dict "key" . "path" "ca.crt"))) -}}
{{- end -}}
{{- toYaml $out -}}
{{- end -}}

{{/* The key of the configuration file the chart manages for the docs search, set on the dict "managed" of quader.config. Argument: dict "root" . "managed" <the managed dict>. */}}
{{- define "quader.docsSearchManagedConfig" -}}
{{- if include "quader.docsSearchOn" .root -}}
{{- $agent := get .managed "agent" | default (dict) -}}
{{- $_ := set $agent "docs_search_url" (include "quader.docsSearchURL" .root) -}}
{{- if include "quader.docsSearchCAKey" .root -}}
{{- $_ := set $agent "docs_search_ca_file" "/var/run/secrets/quader/docs-search-ca/ca.crt" -}}
{{- end -}}
{{- $_ := set .managed "agent" $agent -}}
{{- end -}}
{{- end -}}

{{/*
The checks of docsSearch.enabled: the address is https (a query says what a user works on), and the address and the CA file are the
chart's. Quader verifies the pod with the CA of docsSearch.tls.caKey alone (Q-AGENT-40), or with the system roots when it is empty.
*/}}
{{- define "quader.validateDocsSearch" -}}
{{- if include "quader.docsSearchOn" . -}}
{{- $v := .Values -}}
{{- if not (dig "tls" "enabled" true $v.docsSearch) -}}
{{- fail "quader: docsSearch.tls.enabled is false: Quader reaches the docs search over https only (Q-AGENT-29); keep it true" -}}
{{- end -}}
{{- range $k := list "docs_search_url" "docs_search_ca_file" -}}
{{- if hasKey ($v.config.agent | default dict) $k -}}
{{- fail (printf "quader: config.agent.%s is managed by the chart while docsSearch.enabled: the docs search's Service and the CA of its Secret" $k) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
