{{/*
The SCIM connector's token declared in the values (docs/spec/identity-and-authentication.md R-AUTH-039, Q-AUTH-661): scim.token names an
existing Secret whose key holds a service-account token (qdr_sat_, quader admin scim token generate). The chart renders
config.auth.scim.token_file and secret_name, never a value, and projects the Secret into the migration Job alone, which stores its hash
(quader migrate); no replica mounts it. The source is optional, so a missing Secret lets the Job start and fail naming auth.scim.token_file
instead of waiting on a volume. Without scim.token.existingSecret the settings page issues the token.
*/}}

{{/* The directory of the volume; the file is token below it. */}}
{{- define "quader.scimTokenDir" -}}/var/run/secrets/quader/scim-token{{- end -}}

{{/* The Secret of the declared connector token, "" when none is declared. Argument: the root context. */}}
{{- define "quader.scimTokenSecret" -}}
{{- dig "token" "existingSecret" "" (.Values.scim | default dict) -}}
{{- end -}}

{{/*
config.auth.scim.token_file and secret_name, set on the dict "managed" of quader.config while a Secret is declared. Argument: dict "root" .
"managed" <the managed dict, whose auth member exists>.
*/}}
{{- define "quader.scimManagedConfig" -}}
{{- with include "quader.scimTokenSecret" .root -}}
{{- $auth := get $.managed "auth" -}}
{{- $_ := set $auth "scim" (dict "token_file" (printf "%s/token" (include "quader.scimTokenDir" $.root)) "secret_name" .) -}}
{{- end -}}
{{- end -}}

{{/* The volume mount of the token file in the migration Job's container; nothing without a declared Secret. Argument: the root context. */}}
{{- define "quader.scimTokenMount" -}}
{{- if include "quader.scimTokenSecret" . -}}
- name: scim-token
  mountPath: {{ include "quader.scimTokenDir" . }}
  readOnly: true
{{- end -}}
{{- end -}}

{{/* The projected volume of the token file: one optional source, the key at token, read-only. Argument: the root context. */}}
{{- define "quader.scimTokenVolume" -}}
{{- with include "quader.scimTokenSecret" . -}}
- name: scim-token
  projected:
    defaultMode: 0440
    sources:
      - secret:
          name: {{ . }}
          optional: true
          items:
            - key: {{ dig "token" "key" "token" ($.Values.scim | default dict) | quote }}
              path: token
{{- end -}}
{{- end -}}

{{/* config.auth.scim.token_file and secret_name are the chart's to render from scim.token. */}}
{{- define "quader.validateSCIM" -}}
{{- $sc := dig "auth" "scim" (dict) .Values.config -}}
{{- if or (hasKey $sc "token_file") (hasKey $sc "secret_name") -}}
{{- fail "quader: config.auth.scim.token_file and secret_name are rendered by the chart from scim.token.existingSecret and must not be set" -}}
{{- end -}}
{{- end -}}
