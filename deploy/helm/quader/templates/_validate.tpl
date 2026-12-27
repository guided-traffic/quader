{{/*
Fail-fast validation (R-HA-029). Every failure names the offending value. Rows of R-HA-029 that
belong to features this chart does not render yet (pooler, gateway, pools) are added with those
features; the backup and restore rows are in templates/_validate_backup.tpl.
*/}}
{{/*
A Gateway API duration (GEP-2257: a sequence of h, m, s and ms terms, "1h30m", "3600s") in milliseconds. The schema
fixes the form, so every term is a number and a unit.
*/}}
{{- define "quader.gatewayDurationMs" -}}
{{- $ms := 0 -}}
{{- range $t := regexFindAll "[0-9]+(ms|h|m|s)" . -1 -}}
{{- $n := int (regexFind "^[0-9]+" $t) -}}
{{- $u := regexFind "(ms|h|m|s)$" $t -}}
{{- if eq $u "h" -}}{{- $ms = add $ms (mul $n 3600000) -}}
{{- else if eq $u "m" -}}{{- $ms = add $ms (mul $n 60000) -}}
{{- else if eq $u "s" -}}{{- $ms = add $ms (mul $n 1000) -}}
{{- else -}}{{- $ms = add $ms $n -}}
{{- end -}}
{{- end -}}
{{- $ms -}}
{{- end -}}

{{/*
The names the chart builds from <fullname> alone that Kubernetes limits (R-HA-029, Q-HA-374): the Service of every kind of pod of
quader.tlsKindTable and the kind's name in its certificate, DNS labels of at most 63 characters, for every kind of the table whether
this release renders it or not, so that switching a kind on never fails for its name; the Services <fullname>-ops,
<fullname>-packages-scan and <fullname>-malware-scanner-clamav-pods (Q-HA-500), the longest of them; the Jobs <fullname>-migrate, <fullname>-restore and <fullname>-post-restore-<8 hex>, whose name is a label
value of their pods; and the CronJobs <fullname>-backup and <fullname>-backup-verify, at most 52, because their controller names a
Job <CronJob>-<10 digits>. The
tightest of them decides how long <fullname> may be: the render fails naming that name and the longest release name and
fullnameOverride that fit. A name that carries a value of the installation (a pool, an endpoint) is checked with that value
(quader.validatePools, quader.validateEndpoints). Argument: the root context.
*/}}
{{- define "quader.validateNames" -}}
{{- $fullname := include "quader.fullname" . -}}
{{- $names := list -}}
{{- range $e := include "quader.tlsKindTable" . | fromYamlArray -}}
{{- $names = append $names (dict "object" "Service" "suffix" $e.kind "len" (len $e.kind) "max" 63) -}}
{{- end -}}
{{- range $s := list "ops" "packages-scan" "malware-scanner-clamav-pods" -}}
{{- $names = append $names (dict "object" "Service" "suffix" $s "len" (len $s) "max" 63) -}}
{{- end -}}
{{- range $s := list "migrate" "restore" -}}
{{- $names = append $names (dict "object" "Job" "suffix" $s "len" (len $s) "max" 63) -}}
{{- end -}}
{{- $names = append $names (dict "object" "Job" "suffix" "post-restore-<8 hex>" "len" (add (len "post-restore-") 8) "max" 63) -}}
{{- range $s := list "backup" "backup-verify" -}}
{{- $names = append $names (dict "object" "CronJob" "suffix" $s "len" (len $s) "max" 52) -}}
{{- end -}}
{{- $room := -1 -}}
{{- $tight := dict -}}
{{- range $n := $names -}}
{{- $r := sub (sub $n.max 1) $n.len -}}
{{- if or (lt $room 0) (lt $r $room) -}}
{{- $room = $r -}}
{{- $tight = $n -}}
{{- end -}}
{{- end -}}
{{- if gt (len $fullname) $room -}}
{{- $name := default .Chart.Name .Values.nameOverride -}}
{{- $fits := printf "set fullnameOverride to at most %d characters" $room -}}
{{- if not .Values.fullnameOverride -}}
{{- $alone := sub (sub $room 1) (len $name) -}}
{{- if gt $alone 0 -}}
{{- $fits = printf "choose a release name of at most %d characters, or one of at most %d that contains %s (then <fullname> is the release name), or %s" $alone $room $name $fits -}}
{{- else -}}
{{- $fits = printf "choose a release name of at most %d characters that contains %s, or %s" $room $name $fits -}}
{{- end -}}
{{- end -}}
{{- fail (printf "quader: the %s name %s-%s has %d characters, at most %d are allowed. Every name the chart builds from <fullname> has to fit, which leaves <fullname> (%s, %d characters) at most %d: %s" $tight.object $fullname $tight.suffix (add (len $fullname) 1 $tight.len) $tight.max $fullname (len $fullname) $room $fits) -}}
{{- end -}}
{{- end -}}

{{- define "quader.validate" -}}
{{- $v := .Values -}}
{{- $cfg := $v.config -}}
{{- $ns := .Release.Namespace -}}

{{- include "quader.validateStorageMoved" . -}}
{{- include "quader.validateNames" . -}}

{{- if not (dig "server" "base_url" "" $cfg) -}}
{{- fail "quader: config.server.base_url is required (example: https://quader.example.com)" -}}
{{- end -}}
{{- if not (dig "database" "host" "" $cfg) -}}
{{- fail "quader: config.database.host is required (example: quader-db-rw.quader.svc)" -}}
{{- end -}}
{{- if not $v.secrets.database.existingSecret -}}
{{- fail "quader: secrets.database.existingSecret is required; the chart never creates a Secret (example: quader-db-app)" -}}
{{- end -}}
{{- include "quader.validateStorage" . -}}
{{- if or (not $v.secrets.encryption.existingSecret) (not $v.secrets.encryption.keys) -}}
{{- fail (printf "quader: secrets.encryption.existingSecret and secrets.encryption.keys are required. The chart never generates the key (a regenerated key would make every sealed value undecryptable). Create the Secret before the first install:\n\n  kubectl -n %s create secret generic quader-encryption-keys \\\n    --from-file=2026-10.key=<(head -c 32 /dev/urandom | base64)\n\nthen set secrets.encryption.existingSecret=quader-encryption-keys and secrets.encryption.keys={2026-10.key}. The file name without .key is the key ID." $ns) -}}
{{- end -}}

{{- /* Login secrets (R-AUTH-004, R-AUTH-014). */ -}}
{{- $oidcSeen := dict -}}
{{- range $i, $o := $v.secrets.oidc -}}
{{- if not (regexMatch "^[a-z0-9][a-z0-9-]{0,31}$" ($o.providerId | default "")) -}}
{{- fail (printf "quader: secrets.oidc[%d].providerId %q must match ^[a-z0-9][a-z0-9-]{0,31}$ (the provider ID of config.auth.oidc.providers, example: corp)" $i ($o.providerId | default "")) -}}
{{- end -}}
{{- if hasKey $oidcSeen $o.providerId -}}
{{- fail (printf "quader: secrets.oidc has two entries for providerId %q" $o.providerId) -}}
{{- end -}}
{{- $_ := set $oidcSeen $o.providerId true -}}
{{- if not $o.existingSecret -}}
{{- fail (printf "quader: secrets.oidc[%d].existingSecret is required for providerId %q (example: quader-oidc-%s)" $i $o.providerId $o.providerId) -}}
{{- end -}}
{{- if not (hasKey (dig "auth" "oidc" "providers" (dict) $cfg) $o.providerId) -}}
{{- fail (printf "quader: secrets.oidc[%d].providerId %q has no provider of that ID in config.auth.oidc.providers" $i $o.providerId) -}}
{{- end -}}
{{- if dig "auth" "oidc" "providers" $o.providerId "client_secret_file" "" $cfg -}}
{{- fail (printf "quader: config.auth.oidc.providers.%s.client_secret_file is managed by the chart while secrets.oidc names the provider and must not be set" $o.providerId) -}}
{{- end -}}
{{- end -}}

{{- /* Provider connections (R-CI-037): an app's client secret comes from secrets.ciProviders and so only into the api pods. */ -}}
{{- $ciSeen := dict -}}
{{- $ciDeclared := dict -}}
{{- range (dig "ci" "providers" (list) $cfg) -}}
{{- $_ := set $ciDeclared (.name | default "") . -}}
{{- end -}}
{{- range $i, $c := $v.secrets.ciProviders -}}
{{- if hasKey $ciSeen ($c.name | default "") -}}
{{- fail (printf "quader: secrets.ciProviders has two entries for name %q" $c.name) -}}
{{- end -}}
{{- $_ := set $ciSeen ($c.name | default "") true -}}
{{- if not $c.existingSecret -}}
{{- fail (printf "quader: secrets.ciProviders[%d].existingSecret is required for name %q (example: quader-ci-%s)" $i $c.name $c.name) -}}
{{- end -}}
{{- if not (hasKey $ciDeclared ($c.name | default "")) -}}
{{- fail (printf "quader: secrets.ciProviders[%d].name %q has no entry of that name in config.ci.providers" $i ($c.name | default "")) -}}
{{- end -}}
{{- end -}}
{{- range $name, $p := $ciDeclared -}}
{{- if $p.client_secret_file -}}
{{- fail (printf "quader: config.ci.providers entry %q: client_secret_file is managed by the chart; name the Secret in secrets.ciProviders" $name) -}}
{{- end -}}
{{- if and $p.client_id (not (hasKey $ciSeen $name)) -}}
{{- fail (printf "quader: config.ci.providers entry %q has a client_id and no entry in secrets.ciProviders: its client secret would have to come through extraEnv, extraEnvFrom, extraVolumes or extraVolumeMounts, which every Deployment receives. Add {name: %s, existingSecret: <Secret>} to secrets.ciProviders, or leave client_id out so users paste a token" $name $name) -}}
{{- end -}}
{{- end -}}

{{- /* A provider with a client secret gets it from secrets.oidc and so only on the api pods: the global extraEnv, extraEnvFrom, extraVolumes and extraVolumeMounts reach every Deployment and would spread it to packages and worker pods (R-AUTH-014, Q-HA-79). */ -}}
{{- range $id, $prov := (dig "auth" "oidc" "providers" (dict) $cfg) -}}
{{- if and (ne (dig "client_auth_method" "client_secret_basic" $prov) "none") (not (hasKey $oidcSeen $id)) -}}
{{- fail (printf "quader: config.auth.oidc.providers.%s has client_auth_method %s and no entry in secrets.oidc: its client secret would have to come through extraEnv, extraEnvFrom, extraVolumes or extraVolumeMounts, which every Deployment receives, and the secret would leave the api pods. Add {providerId: %s, existingSecret: <Secret>} to secrets.oidc, or set client_auth_method: none for a public client" $id (dig "client_auth_method" "client_secret_basic" $prov) $id) -}}
{{- end -}}
{{- end -}}

{{- /* Valkey (R-HA-056). */ -}}
{{- if not $v.secrets.valkey.existingSecret -}}
{{- fail "quader: secrets.valkey.existingSecret is required (example: quader-valkey)" -}}
{{- end -}}
{{- $mode := dig "valkey" "mode" "sentinel" $cfg -}}
{{- if eq $mode "sentinel" -}}
{{- $addrs := dig "valkey" "sentinel" "addresses" (list) $cfg -}}
{{- if not $addrs -}}
{{- fail "quader: config.valkey.sentinel.addresses is required with config.valkey.mode: sentinel" -}}
{{- end -}}
{{- if not (dig "valkey" "sentinel" "primary_name" "" $cfg) -}}
{{- fail "quader: config.valkey.sentinel.primary_name is required with config.valkey.mode: sentinel (example: quader)" -}}
{{- end -}}
{{- if and $v.highAvailability.enforce (lt (len $addrs) 3) -}}
{{- fail "quader: highAvailability.enforce needs at least 3 entries in config.valkey.sentinel.addresses" -}}
{{- end -}}
{{- else if or (eq $mode "endpoint") (eq $mode "standalone") -}}
{{- /* A primary endpoint is a production topology beside Sentinel (INV-12, owner 2026-12-06); one instance is not. */ -}}
{{- if and $v.highAvailability.enforce (eq $mode "standalone") -}}
{{- fail "quader: highAvailability.enforce refuses config.valkey.mode: standalone; use config.valkey.mode: sentinel, or endpoint for a managed Valkey whose primary endpoint follows a failover" -}}
{{- end -}}
{{- if not (dig "valkey" "address" "" $cfg) -}}
{{- fail (printf "quader: config.valkey.address is required with config.valkey.mode: %s" $mode) -}}
{{- end -}}
{{- else -}}
{{- fail (printf "quader: config.valkey.mode %q is not supported; use sentinel, endpoint (a primary endpoint that follows a failover) or standalone (development only)" $mode) -}}
{{- end -}}
{{- if and (eq (dig "valkey" "tls" "mode" "verify-full" $cfg) "disable") (not (dig "valkey" "allow_insecure" false $cfg)) -}}
{{- fail "quader: config.valkey.tls.mode: disable needs config.valkey.allow_insecure: true" -}}
{{- end -}}
{{- if and (eq (dig "metrics" "auth" "none" $cfg) "static") (not $v.secrets.metricsToken.existingSecret) -}}
{{- fail "quader: config.metrics.auth: static needs secrets.metricsToken.existingSecret" -}}
{{- end -}}

{{- /* TLS (R-HA-063, Q-HA-32). */ -}}
{{- $t := $v.tls -}}
{{- if $t.enabled -}}
{{- /* A pair per kind of pod (R-HA-063, Q-HA-345, Q-HA-347): issued by tls.certManager.issuerRef, or an existing Secret per kind, never both, never one Secret for two kinds. */ -}}
{{- $kinds := include "quader.tlsKinds" . | fromYamlArray -}}
{{- $named := list -}}
{{- range $e := include "quader.tlsKindTable" . | fromYamlArray -}}
{{- $k := $e.kind -}}
{{- with index $t.existingSecrets $k -}}{{- $named = append $named $k -}}{{- end -}}
{{- end -}}
{{- if and $t.certManager.issuerRef.name $named -}}
{{- fail (printf "quader: tls.certManager.issuerRef.name and tls.existingSecrets.%s are both set: the chart issues the pairs with an issuer, or the Secrets name them, not both (R-HA-063)" (first $named)) -}}
{{- end -}}
{{- if not $t.certManager.issuerRef.name -}}
{{- if not $named -}}
{{- fail "quader: tls.certManager.issuerRef.name or tls.existingSecrets is required while tls.enabled is true (default): every kind of pod has a pair of its own (R-HA-063). Name a cert-manager issuer (example: tls.certManager.issuerRef.name: cluster-ca, tls.certManager.issuerRef.kind: ClusterIssuer) and the chart issues them, or name an existing Secret per kind in tls.existingSecrets (api, packages, worker, vuln-scanner-trivy, malware-scanner-clamav, malware-updater-freshclam), or opt out with tls.enabled: false (plain HTTP inside the cluster)" -}}
{{- end -}}
{{- $seen := dict -}}
{{- range $k := $kinds -}}
{{- $s := index $t.existingSecrets $k -}}
{{- if not $s -}}
{{- fail (printf "quader: tls.existingSecrets.%s is required while tls.existingSecrets names the pairs: every kind of pod the chart renders (%s) has a Secret of its own with tls.crt, tls.key and ca.crt, for <fullname>-%s.<namespace>.svc (R-HA-063)" $k (join ", " $kinds) $k) -}}
{{- end -}}
{{- if hasKey $seen $s -}}
{{- fail (printf "quader: tls.existingSecrets.%s and tls.existingSecrets.%s name the same Secret %s: every kind of pod has a pair of its own (R-HA-063, Q-HA-347)" (get $seen $s) $k $s) -}}
{{- end -}}
{{- $_ := set $seen $s $k -}}
{{- end -}}
{{- end -}}
{{- if $v.ingress.enabled -}}
{{- $bt := $v.ingress.backendTLS -}}
{{- if and $bt.verify (eq $bt.controller "traefik") (not (and $bt.serversTransports.api $bt.serversTransports.packages)) -}}
{{- fail "quader: ingress.backendTLS.serversTransports.api and .packages are required for controller traefik while ingress.backendTLS.verify is true (<namespace>-<name>@kubernetescrd of a ServersTransport per kind, each with that kind's name as serverName, R-HA-063), or set ingress.backendTLS.verify: false" -}}
{{- end -}}
{{- if and $t.clientCA.secretName (eq $bt.controller "haproxy") (not $bt.clientCertSecret) -}}
{{- fail "quader: tls.clientCA requires ingress.backendTLS.clientCertSecret with controller haproxy: quader demands a client certificate and HAProxy Ingress needs a Secret with tls.crt and tls.key to present" -}}
{{- end -}}
{{- end -}}
{{- if and (or $t.clientCA.dnsNames $t.clientCA.crlSecretName) (not $t.clientCA.secretName) -}}
{{- fail "quader: tls.clientCA.dnsNames and tls.clientCA.crlSecretName need tls.clientCA.secretName: without the client CA no client certificate is asked for (R-ARCH-035)" -}}
{{- end -}}
{{- if and $v.tls.backendTLSPolicy.enabled (not $t.backendTLSPolicy.caConfigMapName) -}}
{{- fail "quader: tls.backendTLSPolicy.caConfigMapName is required with tls.backendTLSPolicy.enabled (a ConfigMap with the CA as ca.crt)" -}}
{{- end -}}
{{- else -}}
{{- if or $t.clientCA.secretName $t.clientCA.dnsNames $t.clientCA.crlSecretName $t.backendTLSPolicy.enabled -}}
{{- fail "quader: tls.clientCA and tls.backendTLSPolicy need tls.enabled: true" -}}
{{- end -}}
{{- end -}}

{{- /* The edge values of the role Services (R-HA-044): the API server refuses each with a type that takes none. */ -}}
{{- $svc := $v.service -}}
{{- if and $svc.loadBalancerSourceRanges (ne $svc.type "LoadBalancer") -}}
{{- fail (printf "quader: service.loadBalancerSourceRanges needs service.type: LoadBalancer (it is %s): only a load balancer admits by client address" $svc.type) -}}
{{- end -}}
{{- if and $svc.externalTrafficPolicy (eq $svc.type "ClusterIP") -}}
{{- fail "quader: service.externalTrafficPolicy needs service.type LoadBalancer or NodePort: a ClusterIP Service takes no external traffic" -}}
{{- end -}}
{{- if and (eq $svc.ipFamilyPolicy "SingleStack") (gt (len $svc.ipFamilies) 1) -}}
{{- fail (printf "quader: service.ipFamilies lists %s while service.ipFamilyPolicy is SingleStack; list one family, or set PreferDualStack or RequireDualStack (R-HA-044)" (join ", " $svc.ipFamilies)) -}}
{{- end -}}

{{- /* Gateway API exposure (R-HA-038, R-HA-053, R-HA-029). */ -}}
{{- if and $v.gateway.create.enabled (not $v.gateway.enabled) -}}
{{- fail "quader: gateway.create.enabled needs gateway.enabled: the Gateway of the release routes only through the chart's HTTPRoute" -}}
{{- end -}}
{{- if $v.gateway.enabled -}}
{{- if not (.Capabilities.APIVersions.Has "gateway.networking.k8s.io/v1/HTTPRoute") -}}
{{- fail "quader: gateway.enabled needs the Gateway API in the cluster (gateway.networking.k8s.io/v1 HTTPRoute, CRDs v1.2 or later, Standard channel); install the CRDs, or set gateway.enabled: false. With helm template, pass --api-versions gateway.networking.k8s.io/v1/HTTPRoute" -}}
{{- end -}}
{{- $gc := $v.gateway.create -}}
{{- if not (or $v.gateway.parentRefs $gc.enabled) -}}
{{- fail "quader: gateway.parentRefs is required with gateway.enabled: the Gateway the HTTPRoute attaches to (example: [{name: shared, namespace: gateway-system, sectionName: https}]), or let the chart create one with gateway.create.enabled (R-HA-053)" -}}
{{- end -}}
{{- /* The Gateway of the release (R-HA-053). */ -}}
{{- if $gc.enabled -}}
{{- if not (.Capabilities.APIVersions.Has "gateway.networking.k8s.io/v1/Gateway") -}}
{{- fail "quader: gateway.create.enabled needs the Gateway API in the cluster (gateway.networking.k8s.io/v1 Gateway, CRDs v1.2 or later, Standard channel); install the CRDs, or set gateway.create.enabled: false. With helm template, pass --api-versions gateway.networking.k8s.io/v1/Gateway" -}}
{{- end -}}
{{- if not $gc.gatewayClassName -}}
{{- fail "quader: gateway.create.gatewayClassName is required with gateway.create.enabled: the GatewayClass of the installed implementation (example: envoy-gateway; kubectl get gatewayclass lists them)" -}}
{{- end -}}
{{- if not $gc.listeners -}}
{{- fail "quader: gateway.create.listeners is required with gateway.create.enabled: a Gateway without a listener accepts no connection (example: [{name: https, protocol: HTTPS, port: 443, tls: {certificateRefs: [{name: quader-tls}]}}])" -}}
{{- end -}}
{{- $names := dict -}}
{{- range $l := include "quader.extension" (dict "root" . "value" $gc.listeners) | fromYamlArray -}}
{{- if hasKey $names (toString $l.name) -}}
{{- fail (printf "quader: gateway.create.listeners names the listener %s twice; every listener of a Gateway has a name of its own" $l.name) -}}
{{- end -}}
{{- $_ := set $names (toString $l.name) true -}}
{{- $ltls := $l.tls | default dict -}}
{{- if and (eq (toString $l.protocol) "HTTPS") (not (or $ltls.certificateRefs $ltls.options)) -}}
{{- fail (printf "quader: gateway.create.listeners entry %s is HTTPS without tls.certificateRefs: the Gateway terminates TLS with a Secret the chart does not create; name an existing one, or the one cert-manager issues through gateway.create.annotations (example: tls: {certificateRefs: [{name: quader-tls}]})" $l.name) -}}
{{- end -}}
{{- end -}}
{{- if not (include "quader.gatewayRouteListeners" . | fromYamlArray) -}}
{{- fail "quader: gateway.create.listeners has no HTTPS listener: the HTTPRoute attaches only to the Gateway's HTTPS listeners, so Quader is never served in plain text (Q-HA-562); add an HTTPS listener, or, where a load balancer in front of the Gateway ends TLS, set gateway.create.routeHTTPListeners: true" -}}
{{- end -}}
{{- end -}}
{{- $reqMs := int (include "quader.gatewayDurationMs" $v.gateway.timeouts.request) -}}
{{- $backMs := int (include "quader.gatewayDurationMs" $v.gateway.timeouts.backendRequest) -}}
{{- if and (gt $reqMs 0) (gt $backMs $reqMs) -}}
{{- fail (printf "quader: gateway.timeouts.backendRequest (%s) must not exceed gateway.timeouts.request (%s)" $v.gateway.timeouts.backendRequest $v.gateway.timeouts.request) -}}
{{- end -}}
{{- end -}}

{{- /* The ServiceMonitor reads the CA Secret of the scrape from its own namespace (R-HA-045). */ -}}
{{- if and $v.metrics.serviceMonitor.enabled $v.tls.enabled $v.metrics.serviceMonitor.namespace (ne $v.metrics.serviceMonitor.namespace $ns) -}}
{{- fail (printf "quader: metrics.serviceMonitor.namespace (%s) must be the release namespace (%s) while tls.enabled is true: the Prometheus operator reads the CA Secret of the scrape (ca.crt of the Secret of the kind api) from the namespace of the ServiceMonitor" $v.metrics.serviceMonitor.namespace $ns) -}}
{{- end -}}

{{- /* The trusted CA bundle (R-HA-043): one source, files to mount, and with useForObjectStore one file, the ca_file of every connection without a ca of its own. */ -}}
{{- $ca := $v.trustedCA -}}
{{- if and $ca.existingSecret $ca.existingConfigMap -}}
{{- fail "quader: trustedCA.existingSecret and trustedCA.existingConfigMap are both set; name one source (example: trustedCA.existingConfigMap: corp-ca-bundle)" -}}
{{- end -}}
{{- if and (or $ca.existingSecret $ca.existingConfigMap) (not $ca.keys) -}}
{{- fail "quader: trustedCA.keys is empty while a source is named; list the files of the source that hold the PEM bundles (example: [ca-bundle.crt])" -}}
{{- end -}}
{{- if $ca.useForObjectStore -}}
{{- if not (or $ca.existingSecret $ca.existingConfigMap) -}}
{{- fail "quader: trustedCA.useForObjectStore is true, but trustedCA.existingSecret and trustedCA.existingConfigMap are empty; name the source of the bundle" -}}
{{- end -}}
{{- if ne (len $ca.keys) 1 -}}
{{- fail (printf "quader: trustedCA.useForObjectStore needs exactly one file in trustedCA.keys, because a connection's ca_file is one file (trustedCA.keys has %d)" (len $ca.keys)) -}}
{{- end -}}
{{- end -}}

{{- if and $v.secrets.objectStoreProxy.existingSecret (not (dig "storage" "object_store" "http" "proxy_url" "" $cfg)) -}}
{{- fail "quader: secrets.objectStoreProxy needs config.storage.object_store.http.proxy_url: the credential goes to that proxy alone (example: http://egress.corp.example:3128)" -}}
{{- end -}}

{{- if and (dig "auth" "break_glass" "enabled" false $cfg) (not $v.secrets.breakGlass.existingSecret) -}}
{{- fail "quader: config.auth.break_glass.enabled is true, but secrets.breakGlass.existingSecret is empty: name the Secret with the local administrator's password (R-AUTH-014)" -}}
{{- end -}}

{{- /* Keys the chart manages (R-HA-030): setting one inside config is refused. The *_file keys of a connection's element are checked per element in quader.validateStorage. */ -}}
{{- $managedPaths := list "storage.spool.dir" "database.username_file" "database.password_file" "database.ssl_root_cert_file" "database.ssl_cert_file" "database.ssl_key_file" "valkey.username_file" "valkey.password_file" "valkey.sentinel.username_file" "valkey.sentinel.password_file" "valkey.tls.ca_file" "valkey.tls.cert_file" "valkey.tls.key_file" "metrics.bearer_token_file" "auth.break_glass.password_file" "secrets.encryption_key_files" "secrets.active_key_id" "server.endpoints" "backup.manual_run" "backup.source" "backup.target.ca_file" "backup.target.credentials.access_key_id_file" "backup.target.credentials.secret_access_key_file" "backup.target.credentials.session_token_file" "storage.object_store.http.proxy_credentials_file" "jobs.workers.downloads" "jobs.workers.mirror" "jobs.workers.index" "jobs.workers.contents" -}}
{{- if $t.enabled -}}
{{- $managedPaths = concat $managedPaths (list "server.tls" "server.ops_tls") -}}
{{- end -}}
{{- $managedPaths = concat $managedPaths (include "quader.scannerManagedPaths" . | fromYamlArray) -}}
{{- range $path := $managedPaths -}}
{{- $cur := $cfg -}}
{{- $found := true -}}
{{- range splitList "." $path -}}
{{- if and $found (kindIs "map" $cur) (hasKey $cur .) -}}
{{- $cur = index $cur . -}}
{{- else -}}
{{- $found = false -}}
{{- end -}}
{{- end -}}
{{- if $found -}}
{{- fail (printf "quader: config.%s is managed by the chart and must not be set (secret file paths come from the secrets values, TLS comes from the tls values, the spool directory is fixed, endpoints come from the endpoints values, the slots of the long queues from worker.slots)" $path) -}}
{{- end -}}
{{- end -}}

{{- include "quader.validateRoles" . -}}
{{- include "quader.validateVulnScanner" . -}}
{{- include "quader.validateMalware" . -}}
{{- include "quader.validateDocsSearch" . -}}
{{- include "quader.validateSignatures" . -}}
{{- include "quader.validateSigning" . -}}
{{- include "quader.validateUpstreamAccounts" . -}}
{{- /* The Bastion registrations declared in bastions.declared (R-BAS-127, templates/_bastions.tpl). */ -}}
{{- include "quader.validateBastions" . -}}
{{- /* The SCIM connector's token declared in scim.token (R-AUTH-039, templates/_scim.tpl). */ -}}
{{- include "quader.validateSCIM" . -}}

{{- /* The PrometheusRule (R-HA-045): a name in disabledAlerts that is no alert is a typo. */ -}}
{{- $alertNames := include "quader.rules.names" . | fromJsonArray -}}
{{- range $v.metrics.prometheusRule.disabledAlerts -}}
{{- if not (has . $alertNames) -}}
{{- fail (printf "quader: metrics.prometheusRule.disabledAlerts names %q, which is no alert of the chart (%s)" . (join ", " $alertNames)) -}}
{{- end -}}
{{- end -}}

{{- include "quader.validateEndpoints" . -}}
{{- include "quader.validateBackup" . -}}
{{- end -}}

{{/*
Endpoints (R-EP-008, R-HA-029): every failure names the value. Argument: the root context.
*/}}
{{- define "quader.validateEndpoints" -}}
{{- $v := .Values -}}
{{- $fullname := include "quader.fullname" . -}}
{{- $ports := dict -}}
{{- $hostOwner := dict -}}
{{- $wild := dict -}}
{{- $baseHost := include "quader.baseHost" . -}}
{{- if $baseHost -}}
{{- $_ := set $hostOwner $baseHost "config.server.base_url" -}}
{{- end -}}
{{- range (dig "server" "additional_base_urls" (list) $v.config) -}}
{{- $_ := set $hostOwner ((urlParse .).hostname | lower) "config.server.additional_base_urls" -}}
{{- end -}}
{{- range $h := (dig "default" "hosts" (list) $v.endpoints) -}}
{{- $_ := set $hostOwner (lower $h) "endpoints.default.hosts" -}}
{{- end -}}
{{- if dig "default" "auth" "clientCertificates" false $v.endpoints -}}
{{- fail "quader: endpoints.default.auth.clientCertificates: client certificates are a credential on a further endpoint only, whose listener verifies them (tls.clientCaSecret) (R-EP-010)" -}}
{{- end -}}
{{- $names := include "quader.endpointNames" . | fromYamlArray -}}
{{- range $name := $names -}}
{{- $raw := index $v.endpoints $name -}}
{{- $key := printf "endpoints.%s" $name -}}
{{- if not (regexMatch "^[a-z][a-z0-9-]{0,19}$" $name) -}}
{{- fail (printf "quader: %s: the endpoint name must match ^[a-z][a-z0-9-]{0,19}$" $key) -}}
{{- end -}}
{{- if gt (add (len $fullname) 4 (len $name)) 63 -}}
{{- fail (printf "quader: %s: the Service name %s-ep-%s has %d characters, at most 63 are allowed; shorten the endpoint name or set fullnameOverride" $key $fullname $name (add (len $fullname) 4 (len $name))) -}}
{{- end -}}
{{- $e := include "quader.endpoint" (dict "root" $ "name" $name) | fromYaml -}}
{{- if not (hasKey $raw "port") -}}
{{- fail (printf "quader: %s.port is required (example: 8443)" $key) -}}
{{- end -}}
{{- if or (eq (int $e.port) 8080) (eq (int $e.port) 8081) -}}
{{- fail (printf "quader: %s.port %d is taken by the default client listener (8080) or the operations listener (8081)" $key (int $e.port)) -}}
{{- end -}}
{{- if hasKey $ports (toString (int $e.port)) -}}
{{- fail (printf "quader: %s.port %d is already the port of endpoint %s" $key (int $e.port) (get $ports (toString (int $e.port)))) -}}
{{- end -}}
{{- $_ := set $ports (toString (int $e.port)) $name -}}
{{- if not $e.baseUrl -}}
{{- fail (printf "quader: %s.baseUrl is required (example: https://packages.example.com)" $key) -}}
{{- end -}}
{{- $u := urlParse $e.baseUrl -}}
{{- if or (not (has $u.scheme (list "http" "https"))) (not $u.host) (and $u.path (ne $u.path "/")) $u.query $u.fragment $u.userinfo -}}
{{- fail (printf "quader: %s.baseUrl %q must be an origin: a scheme (http or https), a host and an optional port, nothing else" $key $e.baseUrl) -}}
{{- end -}}
{{- /* Surface: ui belongs to the default endpoint (Q-EP-13). */ -}}
{{- if has "ui" $e.surface -}}
{{- fail (printf "quader: %s.surface lists ui; sign-in and the UI belong to the default endpoint (surface_not_supported)" $key) -}}
{{- end -}}
{{- /* SCIM: the connector's token is a service-account token bound to no endpoint (R-AUTH-039, Q-EP-18010). */ -}}
{{- if has "scim" $e.surface -}}
{{- if not (has "sat" $e.tokenTypes) -}}
{{- fail (printf "quader: %s.surface lists scim, so %s.auth.tokenTypes must hold sat: the identity provider sends the SCIM connector's service-account token" $key $key) -}}
{{- end -}}
{{- if $e.boundTokensOnly -}}
{{- fail (printf "quader: %s.surface lists scim, so %s.auth.boundTokensOnly must be false: the SCIM connector's token is bound to no endpoint; give scim an endpoint of its own to keep the others to bound tokens" $key $key) -}}
{{- end -}}
{{- end -}}
{{- /* Hosts: no host in two endpoints (R-EP-001). */ -}}
{{- range $h := include "quader.endpointHosts" $e | fromYamlArray -}}
{{- if hasKey $hostOwner $h -}}
{{- fail (printf "quader: %s: the host %s is also a host of %s" $key $h (get $hostOwner $h)) -}}
{{- end -}}
{{- $_ := set $hostOwner $h (printf "endpoints.%s" $name) -}}
{{- end -}}
{{- if $e.wildcardHost -}}
{{- if not (regexMatch "^\\*\\.[a-z0-9-]+(\\.[a-z0-9-]+)+$" $e.wildcardHost) -}}
{{- fail (printf "quader: %s.wildcardHost %q must be *.<domain> with at least two labels in the domain (example: *.packages.example.com)" $key $e.wildcardHost) -}}
{{- end -}}
{{- if hasKey $wild (lower $e.wildcardHost) -}}
{{- fail (printf "quader: %s.wildcardHost %q is also the wildcard host of endpoint %s" $key $e.wildcardHost (get $wild (lower $e.wildcardHost))) -}}
{{- end -}}
{{- $_ := set $wild (lower $e.wildcardHost) $name -}}
{{- end -}}
{{- /* TLS inputs need TLS on quader's listeners (R-HA-063). */ -}}
{{- if and (not $v.tls.enabled) (or $e.tlsSecret $e.tlsExtraSecrets $e.tlsClientCaSecret $e.tlsClientDnsNames $e.tlsClientCrlSecret) -}}
{{- fail (printf "quader: %s.tls.existingSecret, extraSecrets, clientCaSecret, clientDnsNames and clientCrlSecret need tls.enabled: true" $key) -}}
{{- end -}}
{{- if and (or $e.tlsClientDnsNames $e.tlsClientCrlSecret) (not $e.tlsClientCaSecret) -}}
{{- fail (printf "quader: %s.tls.clientDnsNames and clientCrlSecret need %s.tls.clientCaSecret: without the client CA no client certificate is asked for (R-ARCH-035)" $key $key) -}}
{{- end -}}
{{- /* Client certificates as a credential (R-EP-010, formats/clamav.md R-CLAMAV-010): the endpoint verifies them against its client CA and admits no anonymous request. */ -}}
{{- if and $e.clientCertificates (not $e.tlsClientCaSecret) -}}
{{- fail (printf "quader: %s.auth.clientCertificates requires %s.tls.clientCaSecret: the CAs whose certificates are admitted (key ca.crt)" $key $key) -}}
{{- end -}}
{{- if and $e.clientCertificates $e.anonymous -}}
{{- fail (printf "quader: %s.auth.clientCertificates and %s.auth.anonymous: the endpoint requires a certificate, so no request is anonymous; set auth.anonymous to false" $key $key) -}}
{{- end -}}
{{- /* TLS passthrough (R-EP-008, Q-EP-96): quader ends the client's TLS with the endpoint's own pair, and the controller inspects no path. */ -}}
{{- if $e.tlsPassthrough -}}
{{- $bt := include "quader.endpointBackendTLS" (dict "root" $ "name" $name) | fromYaml -}}
{{- if not $v.tls.enabled -}}
{{- fail (printf "quader: %s.ingress.tlsPassthrough needs tls.enabled: true: quader ends the client's TLS" $key) -}}
{{- end -}}
{{- if not $e.tlsSecret -}}
{{- fail (printf "quader: %s.ingress.tlsPassthrough requires %s.tls.existingSecret: the pair the clients see, for the endpoint's public hosts and of a CA they trust" $key $key) -}}
{{- end -}}
{{- if $e.ingressTLS -}}
{{- fail (printf "quader: %s.ingress.tlsPassthrough and %s.ingress.tls: the controller ends no TLS for a passed-through host, so it takes no tls entries" $key $key) -}}
{{- end -}}
{{- if eq (len (include "quader.surfaceRoles" (dict "root" $ "name" $name) | fromYamlArray)) 2 -}}
{{- fail (printf "quader: %s.ingress.tlsPassthrough with a surface of both roles (%s.surface): a passed-through host has one backend and no path rules" $key $key) -}}
{{- end -}}
{{- if eq $bt.controller "traefik" -}}
{{- fail (printf "quader: %s.ingress.tlsPassthrough with controller traefik: Traefik passes TLS through only with a TCP route of its own; write one, or set %s.service.type: LoadBalancer" $key $key) -}}
{{- end -}}
{{- end -}}
{{- /* The endpoint's Ingress follows the rules of the default one: a merged backendTLS block that verifies with traefik needs a transport per kind it routes to (R-HA-063). */ -}}
{{- if and $v.tls.enabled $e.ingressEnabled (not $e.tlsPassthrough) -}}
{{- $bt := include "quader.endpointBackendTLS" (dict "root" $ "name" $name) | fromYaml -}}
{{- if and $bt.verify (eq $bt.controller "traefik") -}}
{{- range $role := include "quader.surfaceRoles" (dict "root" $ "name" $name) | fromYamlArray -}}
{{- if not (index ($bt.serversTransports | default dict) $role) -}}
{{- fail (printf "quader: %s.ingress.backendTLS.serversTransports.%s is required for controller traefik while verify is true (set it here or in ingress.backendTLS; <namespace>-<name>@kubernetescrd of a ServersTransport that verifies the name the endpoint's %s pods serve), or set %s.ingress.backendTLS.verify: false" $key $role $role $key) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if and $e.tlsClientCaSecret (eq $bt.controller "haproxy") (not $bt.clientCertSecret) -}}
{{- fail (printf "quader: %s.tls.clientCaSecret requires %s.ingress.backendTLS.clientCertSecret (or ingress.backendTLS.clientCertSecret) with controller haproxy: quader demands a client certificate on this endpoint and HAProxy Ingress needs a Secret with tls.crt and tls.key to present" $key $key) -}}
{{- end -}}
{{- end -}}
{{- /* The Service of a surface with families of both roles, and the pool Deployments, must keep a valid name (R-EP-008). The rules of a pool (replicas, budget, spreading, memory) are checked with every Deployment in quader.validateRoles. */ -}}
{{- $names := include "quader.surfaceRoles" (dict "root" $ "name" $name) | fromYamlArray -}}
{{- if and (eq (len $names) 2) (gt (add (len $fullname) 8 (len $name)) 63) -}}
{{- fail (printf "quader: %s: the Service name %s-api-ep-%s has %d characters, at most 63 are allowed; shorten the endpoint name or set fullnameOverride" $key $fullname $name (add (len $fullname) 8 (len $name))) -}}
{{- end -}}
{{- if and $e.poolEnabled (gt (add (len $fullname) 13 (len $name)) 63) -}}
{{- fail (printf "quader: %s.pool: the Deployment name %s-packages-ep-%s has %d characters, at most 63 are allowed; shorten the endpoint name or set fullnameOverride" $key $fullname $name (add (len $fullname) 13 (len $name))) -}}
{{- end -}}
{{- end -}}
{{- /* An exact host of one endpoint that another endpoint's wildcard host covers. */ -}}
{{- range $wh, $owner := $wild -}}
{{- range $h, $hOwner := $hostOwner -}}
{{- if and (ne $hOwner (printf "endpoints.%s" $owner)) (regexMatch (printf "^[a-z0-9-]+%s$" (trimPrefix "*" $wh | replace "." "\\.")) $h) -}}
{{- fail (printf "quader: endpoints.%s.wildcardHost %q covers the host %s of %s" $owner $wh $h $hOwner) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
