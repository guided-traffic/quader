#!/usr/bin/env bash
# Writes quader.yaml of the UI development profile from the state directory (default .dev/ui-dev) that deploy/ui-dev/up.sh
# created: it reads only the paths of the certificates, the secret files, the upstream accounts' files (deploy/dev/upstream-accounts.sh)
# and the spool, and creates no certificate, secret or
# container. up.sh and serve.sh both run it, so a change of the profile's configuration reaches an existing state directory at
# the next backend start, without make ui-dev-up. A key that needs a new file of up.sh still needs up.sh once; this script then
# names the missing file.
# docs/developer/web-ui.md#local-ui-development
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# The ports of the instance (deploy/ui-dev/instance.sh, UI_INSTANCE); its state directory is the default.
# shellcheck source=deploy/ui-dev/instance.sh
. "$root/deploy/ui-dev/instance.sh"
ui_instance "$root"
state="$(cd "${1:-$UI_STATE}" 2>/dev/null && pwd)" || { echo "${1:-$UI_STATE} is missing: run 'make ui-dev-up UI_INSTANCE=$UI_INSTANCE' first" >&2; exit 1; }
certs="$state/certs"
secrets="$state/secrets"

for f in "$certs/ca.crt" "$certs/server.crt" "$certs/server.key" "$secrets/db-user" "$secrets/db-pass" "$secrets/valkey-pass" \
  "$secrets/s3-id" "$secrets/s3-secret" "$secrets/keys/dev.key" "$secrets/break-glass-password" "$secrets/idp-client-secret"; do
  [ -f "$f" ] || { echo "$f is missing: run 'make ui-dev-up' first" >&2; exit 1; }
done
mkdir -p "$state/spool"

# The image scanner of the profile (deploy/ui-dev/scanners.sh, Q-ARCH-1064), unless UI_SCANNERS=0: quader opens its scan listener,
# calls vuln-scanner-grype, records that scanner's report of itself by its name, and fetches Grype's database on the task's schedule
# (the tool is the default, R-VULN-057). Without it the profile names no scanner and fetches no database.
if [ "${UI_SCANNERS:-1}" != 0 ]; then
  scan_listen="  scan_listen: 127.0.0.1:$UI_SCAN_PORT"
  images="  images:
    scanner:
      url: https://127.0.0.1:$UI_VULN_PORT
      server_name: vuln-scanner-grype.quader.test
    registry:
      client_name: vuln-scanner-grype.quader.test"
  image_db="vuln-sync-grype-db: {enabled: true, schedule: \"53 */6 * * *\"}"
else
  scan_listen="" images=""
  image_db="vuln-sync-grype-db: {enabled: false, schedule: \"53 */6 * * *\"}"
fi
# The malware scanning of the profile (deploy/ui-dev/malware.sh, Q-ARCH-1065), unless UI_SCANNERS=0 or UI_MALWARE=0: quader calls
# malware-scanner-clamav, whose container Docker publishes on 127.0.0.1, admits it and the updater malware-updater-freshclam on the scan
# listener's malware routes by their names, and asks the updater for ClamAV's databases. Without it the section names no scanner and no
# updater, and the profile's files read "No scanner" (R-MAL-024).
if [ "${UI_SCANNERS:-1}" != 0 ] && [ "${UI_MALWARE:-1}" != 0 ]; then
  malware="malware:
  scanner:
    url: https://127.0.0.1:$UI_CLAMAV_PORT
    server_name: malware-scanner-clamav.quader.test
  scan_listener:
    client_name: malware-scanner-clamav.quader.test
    updater_client_name: malware-updater-freshclam.quader.test
  updater:
    url: https://127.0.0.1:$UI_FRESHCLAM_PORT
    server_name: malware-updater-freshclam.quader.test"
else
  malware=""
fi
# The accounts of the upstream registries (deploy/dev/upstream-accounts.sh, Q-ARCH-1066): one entry of repositories.upstream_accounts
# (R-REPO-077) per registry whose files up.sh or serve.sh wrote, basic with a username file and bearer without one. secret_name stays
# empty, so the registry's page reads "From the installation's configuration file.". Only the paths enter quader.yaml.
accounts=""
for d in "$state"/upstream-accounts/*/; do
  d="${d%/}"
  [ -f "$d/password" ] || continue
  if [ -f "$d/username" ]; then
    accounts+="
    $(basename "$d"):
      auth_mode: basic
      username_file: \"$d/username\"
      password_file: \"$d/password\""
  else
    accounts+="
    $(basename "$d"):
      auth_mode: bearer
      password_file: \"$d/password\""
  fi
done
repositories=""
[ -z "$accounts" ] || repositories="repositories:
  upstream_accounts:$accounts"
# UI_LOOPBACK_ONLY=1, set by make ui-renders for the quader it starts (Q-UI-2381): every address but loopback is refused, so a call of a
# screen that no walk answers in the browser is answered 502 egress_denied at once, which fails the screen, instead of reading a public
# registry. Without it the default deny list stands, and a remote of the profile reaches its public upstream.
egress_deny=""
[ "${UI_LOOPBACK_ONLY:-0}" != 1 ] || egress_deny='      deny_cidrs: ["0.0.0.0/0", "::/0"]'

# shellcheck disable=SC1111 # the German pages quote with „ and “, which are their text, not shell quotes
cat > "$state/quader.yaml.tmp" <<YAML
# Written by deploy/ui-dev/config.sh at every make ui-dev-up and make ui-dev-backend, so edit the script, not this file.
server:
  # The Angular dev server (make ui-dev-web) is the edge: the browser sees https://localhost:4200 only,
  # and the dev server's proxy sends everything outside /ui/ here.
  listen: 127.0.0.1:$UI_BACKEND_PORT
  ops_listen: 127.0.0.1:$UI_OPS_PORT
  base_url: https://localhost:$UI_WEB_PORT
  # The base URLs of the profile's Bastions: Set up client answers a Bastion's snippets, and the public catalogue's builder builds
  # for a Bastion, only for a base URL listed here (R-BAS-007, R-BAS-104). The render seed's dmz-berlin (web/e2e/renders/bastions.ts)
  # runs nowhere; the profile's Bastion ui-dev (deploy/ui-dev/bastion.sh) answers on https://localhost:$UI_BASTION_PORT.
  additional_base_urls: ["https://packages.dmz-berlin.example.com", "https://localhost:$UI_BASTION_PORT"]
  trusted_proxies: ["127.0.0.1/32", "::1/128"]
  tls:
    certificates:
      - cert_file: "$certs/server.crt"
        key_file: "$certs/server.key"
  # The trust anchor of the links between quader's pods (R-ARCH-038). The role all builds no scanner of any kind (Q-ARCH-563); the
  # profile runs vuln-scanner-grype beside it as two processes (deploy/ui-dev/scanners.sh, Q-ARCH-1064) and malware-scanner-clamav as the
  # chart's pod on Docker (deploy/ui-dev/malware.sh, Q-ARCH-1065), which this process calls and which read from the scan listener below;
  # quader presents server.crt (localhost), and in the role all the CA alone admits a scanner (Q-ARCH-553). With UI_SCANNERS=0 no link of the scanning runs, and the render seed's scanner replicas are rows it writes
  # (web/e2e/renders/scanners.ts).
  internal_tls:
    ca_file: "$certs/ca.crt"
$scan_listen
database:
  host: 127.0.0.1
  port: $UI_PG_PORT
  name: quader
  username_file: "$secrets/db-user"
  password_file: "$secrets/db-pass"
  ssl_mode: verify-full
  ssl_root_cert_file: "$certs/ca.crt"
  preflight:
    allow_superuser: true
valkey:
  mode: standalone
  address: 127.0.0.1:$UI_VALKEY_PORT
  password_file: "$secrets/valkey-pass"
  tls:
    ca_file: "$certs/ca.crt"
storage:
  connections:
    - bucket: quader-blobs
      endpoint: https://127.0.0.1:$UI_S3_PORT
      region: us-east-1
      force_path_style: true
      ca_file: "$certs/ca.crt"
      credentials_source: static
      access_key_id_file: "$secrets/s3-id"
      secret_access_key_file: "$secrets/s3-secret"
  spool:
    dir: "$state/spool"
backup:
  signing:
    # The profile trusts one backup signing key, the public half in backup-signing.pub (R-BAK-033), so that the backups the render seed
    # writes read as signed (web/e2e/renders/backups.ts). Its private half was not kept: the profile signs no backup.
    trusted_keys: ["$(cat "$root/deploy/ui-dev/backup-signing.pub")"]
secrets:
  encryption_key_files: ["$secrets/keys/dev.key"]
  active_key_id: dev
auth:
  # The profile's sign-in provider (test/devidp, https://localhost:<UI_IDP_PORT>, 19090 in instance 1, started by serve.sh): it signs in sam, priya,
  # ada or noor without a password, the kinds of user of the renders (docs/developer/web-ui.md#renders-of-every-screen).
  oidc:
    providers:
      ui-dev:
        display_name: UI development users
        issuer: https://localhost:$UI_IDP_PORT
        client_id: quader-ui-dev
        client_secret_file: "$secrets/idp-client-secret"
  # The sign-in screen offers the provider and the break-glass form instead of leaving for the provider at once.
  login_page:
    auto_redirect: false
  # A session through the provider lasts 8 h idle and 24 h absolute instead of 1 h and 12 h. make ui-renders signs its kinds of
  # user in once, in its setup, and the auditor's screens come last: in a run longer than an hour its session had ended unused, and
  # every auditor screen answered 401 (Test and Release 45378983191 and 45383627038, 2026-11-24).
  # A sign-in counts as recent for as long as its session lasts, so what asks for a recent one (a link shown again, R-AUTH-011) answers
  # late in a pass as it does at its start. The local administrator's session follows the same key.
  sessions:
    idle_timeout: 8h
    absolute_timeout: 24h
    recent_auth_window: 24h
  break_glass:
    enabled: true
    password_file: "$secrets/break-glass-password"
    show_on_login_page: true
    # Longer than the defaults (15m idle, 1h absolute), so a working session is not cut off every hour.
    idle_timeout: 8h
    absolute_timeout: 24h
proxy:
  outbound:
    # The provider is on this machine: its certificate is signed by the profile's CA, and the loopback addresses, which
    # the egress policy refuses by default (R-REPO-038), are allowed. This also lets a remote repository of this profile
    # reach a service on this machine.
    tls:
      ca_files: ["$certs/ca.crt"]
    address_policy:
      allow_cidrs: ["127.0.0.0/8", "::1/128"]
$egress_deny
vulnerabilities:
  sources:
    # The advisory sources default to the public archives; a UI session does not download them. The npm advisories come from
    # the archive the render seed uploads into the mirror repository platform/advisory-mirror (web/e2e/renders/advisories.ts,
    # R-VULN-005), so that the screens show every grade of R-VULN-038, and the R packages' from OSV's CRAN archive the CRAN format's tests
    # read (internal/formats/cran/testdata/osv/all.zip, formats/cran.md R-CRAN-025); until they exist, a sync run fails and says so.
    osv:
      mode: repository
      repository: platform/advisory-mirror
      ecosystems: [npm, CRAN]
    kev:
      mode: "off"
    # The runtimes' end of life (R-VULN-056) from the cut of endoflife.date's document the seed uploads into the same mirror
    # (web/e2e/renders/seed.ts syncEndOfLife), so that a package whose runtime has ended grades C without a request to the network.
    eol:
      mode: repository
      repository: platform/advisory-mirror
    # The exploit probabilities (R-VULN-030), an operator's option the profile switches on: from the made-up EPSS file of the advisories'
    # CVE aliases the seed uploads into the same mirror (web/e2e/renders/seed.ts syncExploitProbabilities), never from FIRST.
    epss:
      mode: repository
      repository: platform/advisory-mirror
$images
$malware
$repositories
signatures:
  trust_root:
    # Nor does it refresh the public Sigstore root from tuf-repo-cdn.sigstore.dev (R-SIG-017), which nine requests at every start did:
    # the profile's root is the snapshot the release embeds (internal/signatures/shipped/data). The section on Settings > Signatures
    # shows it as the snapshot of the release; the walk answers a refreshed root, with and without a failure, in the browser (Q-UI-1047).
    refresh: false
system:
  # Nor does it ask the public chart repository for the newest released version (R-OPS-1080): nothing listens at this address, so the
  # card on the dashboard shows a failed check; the renders answer it in the browser (web/e2e/renders/release-check.ts). The switch
  # stays the administrator's, so Settings > General shows it as it is.
  release_index_url: "https://127.0.0.1:1/index.yaml"
maintenance:
  tasks:
    # The image scanning's database: Grype's archive of about 218 MB from grype.anchore.io into upstream/scanner-grype the first
    # time, then a check of its listing every sixth hour (R-VULN-057); scanners.sh starts it once at every start. Off with
    # UI_SCANNERS=0, where "Fetch the image database now" on Admin area > Advisory sources runs it once.
    $image_db
ui:
  # The imprint and the privacy notice of the profile (R-UI-225), for the renders and the walks: an operator's texts with an address
  # block (a backslash at a line's end is Markdown's line break, written twice here for the shell), a table, links of the three kinds and an
  # image the renderer shows as a link; the privacy notice in German only, so the English screens show the note and the German text,
  # and about two pages long, so its drawer shows that the text scrolls inside it (R-UI-226). The chart's default is no text at all.
  legal:
    imprint:
      en: |
        Example Operations GmbH\\
        Musterstraße 1\\
        12345 Berlin, Germany

        | Item | Details |
        |---|---|
        | Managing director | Erika Mustermann |
        | Commercial register | Amtsgericht Berlin-Charlottenburg, HRB 123456 |
        | VAT ID | DE123456789 |

        Contact: <legal@example.com>, +49 30 1234567, [www.example.com](https://www.example.com)

        Responsible for the content of this installation: the platform team of Example Operations GmbH, address as above.

        ![Example Operations logo](https://www.example.com/logo.png)
      de: |
        Example Operations GmbH\\
        Musterstraße 1\\
        12345 Berlin

        | Angabe | Wert |
        |---|---|
        | Geschäftsführerin | Erika Mustermann |
        | Handelsregister | Amtsgericht Berlin-Charlottenburg, HRB 123456 |
        | Umsatzsteuer-ID | DE123456789 |

        Kontakt: <legal@example.com>, +49 30 1234567, [www.example.com](https://www.example.com)

        Verantwortlich für den Inhalt dieser Installation: das Plattform-Team der Example Operations GmbH, Anschrift wie oben.

        ![Logo der Example Operations GmbH](https://www.example.com/logo.png)
    privacy:
      de: |
        ## Verantwortlicher

        Example Operations GmbH, Musterstraße 1, 12345 Berlin, <datenschutz@example.com>

        Unseren Datenschutzbeauftragten erreichen Sie unter derselben Anschrift mit dem Zusatz „Datenschutzbeauftragter“ oder unter
        <dsb@example.com>.

        ## Welche Daten diese Installation verarbeitet

        - die Adresse jeder Anfrage und ihre Zeit, 30 Tage lang, um Missbrauch abzuwehren;
        - bei angemeldeten Personen den Namen und die E-Mail-Adresse aus dem Identitätsanbieter;
        - die Downloads je Paket, ohne die Adresse der Person, als Zahl;
        - die Zugriffstoken, die Sie selbst anlegen, mit ihrem Namen, ihrem Ablaufdatum und der Zeit ihrer letzten Nutzung;
        - die Einträge des Prüfprotokolls: wer wann welche Einstellung geändert, ein Paket hochgeladen oder gelöscht hat.

        ## Zwecke und Rechtsgrundlagen

        Wir verarbeiten die Adresse jeder Anfrage, um den Dienst sicher zu betreiben und Angriffe abzuwehren (Art. 6 Abs. 1 lit. f
        DSGVO). Unser berechtigtes Interesse liegt in der Verfügbarkeit und Integrität der Pakete, die unsere Teams und Kunden hier
        beziehen.

        Name und E-Mail-Adresse angemeldeter Personen verarbeiten wir zur Erfüllung des Arbeits- oder Dienstvertrags (Art. 6 Abs. 1
        lit. b DSGVO), denn ohne sie kann niemand Rechte an Projekten erhalten oder eine Änderung nachvollziehen.

        Das Prüfprotokoll führen wir, weil gesetzliche Pflichten zur Nachvollziehbarkeit von Änderungen an Software bestehen (Art. 6
        Abs. 1 lit. c DSGVO).

        ## Empfänger

        Die Daten verlassen die Installation nicht. Den Betrieb der Server übernimmt die Example Hosting AG, Hafenstraße 7, 20457
        Hamburg, als Auftragsverarbeiter nach Art. 28 DSGVO. Eine Übermittlung in ein Drittland findet nicht statt.

        ## Speicherdauer

        | Daten | Speicherdauer |
        |---|---|
        | Adresse und Zeit einer Anfrage | 30 Tage |
        | Name und E-Mail-Adresse | bis zum Ende des Zugangs, danach 90 Tage |
        | Zugriffstoken | bis zu ihrem Ablauf oder Widerruf |
        | Prüfprotokoll | 10 Jahre |
        | Downloads je Paket | ohne Personenbezug, unbefristet |

        ## Cookies

        Diese Installation setzt ein einziges Cookie: das Sitzungs-Cookie nach der Anmeldung. Es ist technisch notwendig, enthält
        keine Angaben über Sie und endet mit der Sitzung. Cookies zu Werbe- oder Analysezwecken setzen wir nicht.

        ## Ihre Rechte

        Sie haben das Recht auf Auskunft (Art. 15 DSGVO), Berichtigung (Art. 16 DSGVO), Löschung (Art. 17 DSGVO) und Einschränkung
        der Verarbeitung (Art. 18 DSGVO), auf Datenübertragbarkeit (Art. 20 DSGVO) und auf Widerspruch gegen eine Verarbeitung aus
        berechtigtem Interesse (Art. 21 DSGVO). Schreiben Sie an <datenschutz@example.com>.

        Sie haben außerdem das Recht auf Beschwerde bei einer Aufsichtsbehörde, für uns bei der Berliner Beauftragten für Datenschutz
        und Informationsfreiheit, Alt-Moabit 59–61, 10555 Berlin.

        ## Änderungen

        Wir passen diese Hinweise an, wenn sich die Verarbeitung ändert. Es gilt die Fassung, die hier steht; Stand: 1. Dezember 2026.
api:
  rate_limits:
    # make ui-renders opens three pages of one user at a time (UI_RENDERS_WORKERS): a full run reached 197 reads of one
    # user in 4 s against the default read budget of 200 per 4 s (50 a second, burst 200), and an earlier run got 429s.
    # One person in one browser stays far below the default; the renders are not one person.
    read:
      requests_per_second: 200
      burst: 800
    # The seed of make ui-renders writes a whole instance as one administrator in a few seconds (projects, repositories,
    # members, policies, the download limits' rules); on a new database it passed the default write budget (10 a second,
    # burst 50) and its rule of the download limits was answered 429. No person writes that fast; the seed does.
    write:
      requests_per_second: 100
      burst: 400
    # Every anonymous request of the renders comes from 127.0.0.1, one client address for the visitors of all three workers: the
    # 82 anonymous screens sent up to 239 requests in 4 s and met the read default (50 a second, burst 200) at the run's start
    # (2026-12-14). Here an address gets the profile's budget of one signed-in reader, as read above (Q-UI-686).
    anonymous:
      requests_per_second: 200
      burst: 800
YAML
mv "$state/quader.yaml.tmp" "$state/quader.yaml"
