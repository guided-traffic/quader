# English to German glossary

Product terms keep one German rendering across all translation files (R-UI-045). Add a row
before using a new term in a German text.

Every German text addresses the reader formally, as "Sie" ("Geben Sie … ein", "Ihre Rolle"), never as "du";
[formal-german.spec.ts](../app/shared/formal-german.spec.ts) refuses an informal pronoun or imperative in a target.

A sentence that names the reader is a unit of its own ("Started by you", "Gestartet von Ihnen"; "no rule for you", "keine Regel
für Sie"), never a sentence with a translated word for the reader put into it: German says the reader "Sie", "Ihnen" or "Ihr" by
the sentence's case, so "Gestartet von Sie" came of the cell's word "Sie" put after "von". The same holds for a kind of caller in a
sentence: a phrase of its own in the sentence's case ("für alle angemeldeten Benutzer"), never a list's label lowered to fit
([Q-UI-1219](../../../docs/spec/api-and-ui.md#q-ui-1219--a-sentence-that-names-the-reader-or-a-kind-of-caller-is-a-unit-of-its-own)).

A term keeps one grammatical gender in every text. "Token" is neuter, "das Token", the form most texts already used when the
screens' second round found 15 masculine ones beside about 36 neuter ones ([Q-UI-1052](../../../docs/spec/api-and-ui.md#q-ui-1052--token-is-neuter-in-every-german-text)); the same spec
refuses a masculine "Token" in a target.

A German word of more than 20 letters carries a soft hyphen, written `&#xAD;`, at a joint of its compound, so that no run of
letters is longer: `Authentifizierungs&#xAD;einstellungen`, `Berechtigungs&#xAD;richtlinien`. The browser draws nothing there
unless the line is too short, and then breaks at the joint with a hyphen; without it the word broke between two letters
("Authentifizierungseinstellung" / "en" in a heading at 390 px, [Q-UI-1091](../../../docs/spec/api-and-ui.md#q-ui-1091--a-long-german-word-carries-soft-hyphens-at-the-joints-of-its-compound-and-a-heading-never-breaks-inside-a-word)).
`make web-i18n-check` names a word without one. A shorter compound that heads a list's column carries one where the word keeps
the list from standing as a table, which the render check `header-word` names in the German pass: `Sicht&#xAD;barkeit`,
`Vor&#xAD;gemerkt` ([Q-UI-2583](../../../docs/spec/api-and-ui.md#q-ui-2583--a-list-that-stands-as-cards-for-a-headers-word-names-the-word-and-a-header-breaks-at-its-soft-hyphen-in-every-engine)). The table below writes the terms without their soft hyphens.

`make web-i18n-check` holds the German file to the terms of [glossary.json](glossary.json), each a term that once had a second
word ("Dienstkonto" beside "Servicekonto", "Besitzer" and "Owner" beside "Eigentümer"): a target whose source names the term
(`en`) holds one of its German words (`de`, also inside a compound; an entry whose English word is also a verb, "claims a name",
"beansprucht", has none), and no target holds a word the entry refuses (`not`). A unit
that rightly says something else is listed in the entry's `except` with the reason ("Credential ID", WebAuthn's name). A term
found with a second word gets an entry there and its row here.

| English | German |
|---|---|
| permission, permission policy | Berechtigung, Berechtigungsrichtlinie |
| project (members; project policy, project service account) | Projekt (Mitglieder; Projekt-Richtlinie, Servicekonto des Projekts) |
| project member, project role (Reader, Developer, Maintainer, Owner) | Projektmitglied, Projektrolle (Leser, Entwickler, Maintainer, Eigentümer) |
| move (a repository to another project) | verschieben |
| repository, repositories | Repository, Repositories (the genitive singular is "des Repositorys") |
| property, property set | Eigenschaft, Eigenschaftsset |
| a property's key, allowed value, "Set by Quader" | Schlüssel, zulässiger Wert, "Von Quader gesetzt" |
| status | Status |
| management API | Management-API |
| user, group | Benutzer, Gruppe |
| service account | Servicekonto |
| system role | Systemrolle |
| token (personal, administration) | das Token, neuter in every text and in compounds (ein Token, kein aktives Token, das ID-Token; Persönliche Token, Token-Verwaltung) |
| endpoint, exposure rule | Endpunkt, Freigaberegel |
| audit log | Audit-Protokoll |
| replica | Replikat |
| drain, drain-safe | Drain, drain-sicher |
| degraded (replica, check) | eingeschränkt |
| stored-secret key, key ring | Schlüssel für gespeicherte Geheimnisse, Schlüsselring |
| sealed value | versiegelter Wert |
| sign in, sign out | anmelden, abmelden |
| command-line login, command-line tool; approve, deny (a login, R-UI-004) | Kommandozeilen-Anmeldung, Kommandozeilen-Werkzeug; genehmigen, ablehnen |
| session | Sitzung |
| files (of a repository), raw files | Dateien, Rohdateien |
| a Hugging Face dataset, its dataset card (formats/huggingface.md R-HF-049) | Dataset (das Dataset, plural Datasets), Dataset-Karte; never "Datensatz", which is a record |
| download address | Download-Adresse |
| principal | Prinzipal |
| credential (what a request signs in with: a password, a token, a certificate) | Zugangsdaten (plural; never "Anmeldedaten" or "Berechtigungsnachweis") |
| owner (of a project, a token) | Eigentümer (never "Besitzer" or "Owner") |
| role binding | Rollenzuweisung |
| Helm configuration (the values of the chart `quader`, wherever a screen marks a value fixed there; never "configuration" alone, "the Helm values" or "the configuration file", R-UI-268) | Helm-Konfiguration (never "Helm-Values", "Helm-Werte" or "Konfigurationsdatei") |
| source (of a role binding: API, Helm configuration) | Quelle (API, Helm-Konfiguration) |
| identity provider | Identitätsanbieter |
| break-glass account | Break-Glass-Konto |
| security key, passkey (the local administrator's second factor, R-AUTH-048); a key declared in the Helm configuration; register a key | Sicherheitsschlüssel, Passkey; ein in der Helm-Konfiguration hinterlegter Schlüssel; einen Schlüssel registrieren |
| relying party ID (the host a security key answers to) | Relying-Party-ID |
| ceiling (configuration limit) | Obergrenze |
| transfer (one answer with a body: a layer of an image, a package of an install; a download a person asks for is many), parallel transfers, Transfers (the group of the limits' editor) | Übertragung, gleichzeitige Übertragungen, Übertragungen |
| draft (unsaved form content) | Entwurf |
| preset (of actions) | Vorlage |
| rotate (a token) | rotieren |
| revoke (a token) | widerrufen |
| group claim | Gruppen-Claim |
| client address | Client-Adresse |
| job, maintenance task | Job, Wartungsaufgabe |
| what a job's progress counts: item, version, package, manifest, record, step (Q-UI-1885) | Element, Version, Paket, Manifest, Datensatz, Schritt (plural Elemente, Versionen, Pakete, Manifeste, Datensätze, Schritte) |
| CI job (a pipeline job that signs in with a CI token) | CI-Job |
| upload, folder | Upload (hochladen), Ordner |
| exposure (mode, rule) | Freigabe (Modus, Regel) |
| surface (of an endpoint) | angebotene Routen |
| pre-release | Vorabversion |
| include / exclude pattern | Einschluss- / Ausschlussmuster |
| load more | Mehr laden |
| package, package name, owner (of a package) | Paket, Paketname, Eigentümer |
| release (a package name) | zurückgeben (not "freigeben", which renders exposure and a gate's release) |
| cache, upstream (of a remote repository) | Cache, Upstream |
| package type | Pakettyp |
| version (of a package) | Version |
| publish (a package) | veröffentlichen |
| install (a package) | installieren |
| client setup, snippet | Client-Einrichtung, Snippet |
| deployment target | Veröffentlichungsziel |
| README | README |
| changelog (of a collection) | Changelog (der) |
| entry point (of a role's argument specs) | Einstiegspunkt |
| ClamAV definition updates (the switch of upstream/clamav) | ClamAV-Definitions-Updates |
| set (of ClamAV databases), in use, outdated | Satz, in Verwendung, veraltet |
| detached signature (of a ClamAV container) | abgetrennte Signatur |
| recently viewed, saved view | Zuletzt angesehen, gespeicherte Ansicht |
| class (of a repository), format settings | Klasse, Formateinstellungen (`npm-Einstellungen`) |
| default (value of a setting) | Standard |
| guide (of a format), how to use (tab) | Anleitung, Verwendung |
| help (area), manual, contents, on this page | Hilfe, Handbuch, Inhalt, Auf dieser Seite |
| theme (the colours: Cold, Warm; R-UI-293), Default (Warm) (the installation's theme in Preferences), Default theme | Theme (Cold, Warm: the names stay English in German too), Standard (Warm), Standard-Theme |
| mode (Light, Dark, System; the stored scheme of Preferences), switch to dark mode temporarily (not saved), at the Bastion switch to dark mode | Modus (Hell, Dunkel, System), vorübergehend zum dunklen Modus wechseln (nicht gespeichert), am Bastion zum dunklen Modus wechseln |
| Settings (the user menu), User settings, Preferences | Einstellungen, Benutzereinstellungen, Präferenzen |
| lockfile | Lockfile |
| unlisted (NuGet version), target framework | nicht gelistet, Zielframework |
| deprecated, deprecate (a version, a collection), deprecation, use instead | veraltet, als veraltet markieren, Veraltet-Markierung, stattdessen verwenden |
| CI identity, CI issuer, mapping (of a CI issuer), tier (of mappings) | CI-Identität, CI-Aussteller, Zuordnung, Ebene |
| claim, claim tester, dry run | Claim, Claim-Tester, Testlauf |
| ID token, exchange (of an ID token for a token) | ID-Token, Austausch |
| provisioning (an installation's configuration written by a pipeline), provisioning pipeline, provisions | Provisionierung, Provisionierungs-Pipeline, provisioniert |
| connected account (at a CI provider), provider connection, connect, disconnect (an account), callback URL | verbundenes Konto, Anbieterverbindung, verbinden, trennen, Callback-URL |
| inline grant, signing key, issuance (of a token) | Inline-Berechtigung, Signaturschlüssel, Ausstellung |
| Bastion (the read-only cache instance), registration (of a Bastion), handshake, grace period | Bastion (plural Bastionen), Registrierung, Handshake, Karenzzeit |
| sign (on a Bastion: what the main installation noticed about it) | Auffälligkeit |
| direct reads from the object store (a Bastion's handover per blob), main installation | direkte Lesezugriffe auf den Objektspeicher, Hauptinstallation |
| finding (a version affected by an advisory), advisory | Befund, Advisory |
| vulnerability, malicious package | Schwachstelle, schädliches Paket |
| a list's statement of a grade and of a malware scan, each naming its subject, the result first ("no vulnerabilities", "2 vulnerabilities · 1 fixable", "Vulnerability scan queued", "No vulnerability scanner"; "No malware", "Malware found", "Malware unchecked", "Malware not checkable", "Malware released") | "keine Schwachstellen", "2 Schwachstellen · 1 behebbar", "Schwachstellen-Prüfung wartet", "Kein Schwachstellen-Scanner"; "keine Malware", "Malware gefunden", "Malware ungeprüft", "Malware nicht prüfbar", "Malware freigegeben" (Q-UI-1708); a status badge keeps its short words beside its label |
| severity (critical, high, medium, low, none, unknown) | Schweregrad (Kritisch, Hoch, Mittel, Niedrig, Keiner, Unbekannt) |
| triage, needs triage | Triage, Triage nötig |
| confirm, dismiss (a finding), dismissed | bestätigen, verwerfen, verworfen |
| block (downloads), lift a block | sperren (Downloads sperren), Sperre aufheben |
| known exploited (CISA list) | bekannt ausgenutzt |
| resolved (finding) | behoben |
| grade (of a version, S to E and N/A), severity bar, end of life (of an OS), scanned, not scanned (a version no scan covers: its format, not an image), unchecked (a visitor's state, its cause not named), no packages found (an image in which the scan found no package) | Bewertung, Schweregrad-Balken, Support-Ende, geprüft, nicht gescannt, ungeprüft, keine Pakete gefunden (Q-UI-2175: the two states read apart, as in English) |
| runtime (a version declares, R-VULN-038), runtime end of life, end-of-life data (the source `eol`), supported (a runtime), supported by a newer release | Laufzeit, Support-Ende der Laufzeit, Daten zum Support-Ende, unterstützt, von einer neueren Version unterstützt |
| advisory source, mirror repository | Advisory-Quelle, Spiegel-Repository |
| security dashboard (admin area), advisory ID (CVE, GHSA) | Sicherheits-Dashboard, Advisory-Kennung |
| mirror (mode of a remote repository), pull-through, pass (of a mirror) | Mirror, Pull-through, Durchlauf |
| mirror state (off, paused, no bound, scheduled, running, waiting, bound reached, failing) | Aus, Pausiert, Keine Grenze, Geplant, Läuft, Wartet, Grenze erreicht, Fehlerhaft |
| Mirror only these packages (`remote.mirror.include`), the packages to mirror | Nur diese Pakete im Mirror, die zu mirrorenden Pakete |
| pause, resume (a mirror); run a pass now, run a full pass | pausieren, fortsetzen; Durchlauf jetzt starten, Vollständigen Durchlauf starten |
| rate-limit wait, bound (of a mirror), discovery (of names) | Rate-Limit-Wartezeit, Grenze, Ermittlung |
| download queue (of a remote repository), bulk download, download state (waiting, running, failed, done, cancelled), retry, attempt, probe (a client's question about a version that starts a download) | Download-Warteschlange, Sammeldownload, Wartet, Läuft, Fehlgeschlagen, Fertig, Abgebrochen, wiederholen, Versuch, Abfrage |
| cleanup rule, cleanup run, Cleanup (a repository's tab), Cleanup rules (the admin area's page), instance-wide (rule) (R-STOR-037 to R-STOR-042, R-UI-282) | Bereinigungsregel, Bereinigungslauf, Bereinigung, Bereinigungsregeln, instanzweit |
| schedule (mark) a version for deletion, scheduled for deletion, Deletion scheduled (a version's badge), Delete scheduled versions now, keep (a version against a rule), exception (of a rule), kept versions | zur Löschung vormerken, zur Löschung vorgemerkt (Vormerkung), Löschung geplant, Vorgemerkte Versionen jetzt löschen, behalten, Ausnahme, behaltene Versionen |
| keep in sync, kept in sync, sync (a download that repeats, R-CUR-027), once, run (of a sync), run now, last run, next run, interval (of the syncs) | aktuell halten, aktuell gehalten, Synchronisierung, einmal, Lauf, jetzt ausführen, letzter Lauf, nächster Lauf, Intervall |
| allow, allowed (a delivery rule; not a gate's release nor exposure, which are both "freigeben"), block, blocked (by a rule), not allowed | erlauben, Erlaubt, sperren, Gesperrt (where a vulnerability block could be meant: "durch eine Regel gesperrt"), Nicht erlaubt |
| delivery mode (Everything except what is blocked, Only what is allowed), delivery rule, delivered, sub-section (a rule's name pattern) | Auslieferungsmodus (Alles außer Gesperrtem, Nur Erlaubtes), Auslieferungsregel, Ausgeliefert, Teilbereich |
| request (an ask for an allow), requested, decline, withdraw (a request), discard (what was fetched for examination) | beantragen, Antrag, Beantragt, ablehnen, zurückziehen, verwerfen |
| Deliver {name} {version} (a switch's name), a setting of its own (a version's rule), reset them (the version rules), Deliver only what is allowed?, change the mode | {name} {version} ausliefern, eigene Einstellung, zurücksetzen, Nur Erlaubtes ausliefern?, Modus ändern |
| range of versions (of a package's allow, R-CUR-026), Limit versions…, All versions, Versions from … up to / below …, Outside the range (a version's badge), Rule: the package's range | Versionsbereich (never "Teilbereich", which is a rule's name pattern), Versionen eingrenzen…, Alle Versionen, Versionen ab … bis / bis unter …, Außerhalb (one word: a reader's badge, Beantragen and In den Cache laden keep the table's form at 1,024 px; the rule line under it names the Versionsbereich), Regel: Versionsbereich des Pakets |
| download ahead (into the cache, before a client asks), fetch for examination, stored for examination, the tab Upstream, upstream catalogue | In den Cache laden, zur Prüfung holen, Zur Prüfung gespeichert, der Reiter Upstream, Upstream-Katalog |
| test connection, upstream URL, negative cache | Verbindung testen, Upstream-URL, negativer Cache |
| keyword (npm), maintainer (npm), package ID (NuGet), short description (Debian), the hint under the upstream search ("offers no search", "enter an image's full name") | Schlüsselwort, Maintainer, Paket-ID, Kurzbeschreibung ("bietet keine Suche", "geben Sie den vollständigen Namen eines Images ein") |
| licence (of the software the build bundles, its notices) | Lizenz (der eingebundenen Software, Hinweise) |
| Debian relations (R-DEB-038): Depends, Pre-Depends, Recommends, Suggests, Enhances, Breaks, Conflicts, Replaces, Provides; source package | the verbs of APT's German output: Hängt ab von, Hängt vorab ab von, Empfiehlt, Schlägt vor, Erweitert, Beschädigt, Kollidiert mit, Ersetzt, Stellt bereit; Quellpaket |
| changelog, copyright file, installed files, package file, data archive (Debian, R-DEB-039) | Changelog (der), Copyright-Datei, Installierte Dateien, Paketdatei, Datenarchiv |
| project switcher, start page of the projects ("Your work"), recently visited (projects) | Projektwechsler, "Ihre Arbeit", Zuletzt besucht |
| storage (the logical size a project is charged), physical size | Speicher (logische Größe, die dem Projekt angerechnet wird), physische Größe |
| storage quota (of a project or a repository, R-STOR-029), quota reached, holds (a size of its quota) | Speicher-Quota (die; kurz Quota, as a mirror's bound "die Speicher-Quota des Projekts"), Quota erreicht, belegt |
| capacity (the guard of the installation's storage, R-STOR-029), warning level, refusal level (Warn at, Refuse uploads at), nearly full, full | Kapazität, Warnstufe, Stufe, ab der Uploads abgelehnt werden (Warnen ab, Uploads ablehnen ab), fast voll, voll |
| backup, backup run, stored backup, backup target | Backup, Backup-Lauf, gespeichertes Backup, Backup-Ziel |
| blob, snapshot, pod (as in the backups screen) | Blob, Snapshot, Pod |
| avatar | Avatar |
| pull (an image), image index, multi-platform image | ziehen, Image-Index, Multi-Plattform-Image |
| Pull, Install, Download (the button beside a version that opens its commands, Q-UI-1066) | Pull (the owner's word and the command's, `docker pull`), Installieren, Herunterladen |
| image (OCI), tag, digest, media type, artifact type, platform (of an image index), image pull secret | Image, Tag, Digest, Medientyp, Artefakttyp, Plattform, Image-Pull-Secret |
| an image's configuration, environment, label, layer, build history, entrypoint, health check (formats/oci.md R-OCI-040) | Konfiguration, Umgebung, Label, Layer (Docker's word, kept), Build-Verlauf, Entrypoint (the Dockerfile's word, kept), Healthcheck |
| Helm chart, chart version, app version, values (a chart's `values.yaml`), maintainer (R-OCI-042) | Helm-Chart, Chart-Version, App-Version, Werte, Maintainer |
| signing key (primary, next, withheld, retired), fingerprint, certificate (public) | Signaturschlüssel (primär, nächster, zurückgehalten, außer Dienst), Fingerabdruck, öffentliches Zertifikat |
| promote (a next key), reinstate (a withheld key), confirm the retirement | hochstufen, wieder einsetzen, Außerdienststellung bestätigen |
| suite, component, architecture, index (of a suite), release (APT), generation | Suite, Komponente, Architektur, Index, Release, Generation |
| collection (Ansible), import task, tombstone (a deleted version number) | Collection, Import-Aufgabe, Grabstein |
| documentation (of a collection), module, plugin, role, parameter, suboption, return value | Dokumentation, Modul, Plugin, Rolle, Parameter, Unteroption, Rückgabewert |
| import log (tab of a version), docs site (link) | Import-Protokoll, Dokumentations-Website |
| terms, input, positional parameters, keyword parameters (sections of a lookup, a filter or a test plugin) | Terme, Eingabe, Positionsparameter, Schlüsselwortparameter |
| configuration of an option (INI entry, environment variable, variable, keyword, command line) | Konfiguration (INI-Eintrag, Umgebungsvariable, Variable, Schlüsselwort, Befehlszeile) |
| visibility, visibility level (Private, Internal, Public), wiki visibility | Sichtbarkeit, Sichtbarkeitsstufe (Privat, Intern, Öffentlich), Sichtbarkeit des Wikis |
| upstream registry (a well-known repository of the project upstream), built-in (project), listed by (virtual repositories) | Upstream-Registry (Plural Upstream-Registrys), integriert, aufgenommen von |
| registries of this installation (an administrator's registry presets, R-REPO-076), preset | Registrys dieser Installation, Vorgabe |
| switch on, switch off, on, off, switch all on | einschalten, ausschalten, an, aus, alle einschalten |
| not switched on, switched off, no longer offered, placeholder (member), take no part, skipped | nicht eingeschaltet, ausgeschaltet, nicht mehr angeboten, Platzhalter, wirkt nicht mit, übersprungen |
| account (of an upstream), archive keys, image scanning | Konto, Archivschlüssel, Image-Analyse |
| system repository (a repository of the project upstream that Quader keeps for its own work), System (its badge among other repositories) | System-Repository (Plural System-Repositories), System |
| malware, malware scan, find (a file in which the scan found malware), signatures (of the malware scan) | Malware, Malware-Prüfung, Malware-Befund, Malware-Signaturen |
| release (a file the malware scan did not pass, for download; an artifact a repository's signature gate does not pass, for that repository), withdraw (a release) | freigeben (Freigabe, freigegeben): zum Download freigeben (malware), für dieses Repository freigeben (signatures); zurückziehen. The screens' word, which the owner approved with the D12 dialog on 2026-12-03 ("D12 freigegeben"); it replaced "zum Download zulassen" (Zulassung). An exposure is "Freigabe" as well but always an endpoint's (Freigaberegel, Modus), while a gate's release names its download or its repository. "zulassen" stays for admit (a pattern admits a file, an endpoint admits client certificates) |
| signature database, checked (an artifact with a verdict), verdict (of the malware scan) | Signaturdatenbank, geprüft, Prüfergebnis |
| scanner replica, image scanner, tool (that a scanner runs), slots (of a scanner), scan listener, state changed | Scanner-Replikat, Image-Scanner, Werkzeug, Slots, Scan-Listener, Zustand geändert |
| signature (of an artifact), signer, sign, invalid signature | Signatur, Signierer (never "Unterzeichner", which ten texts used beside the others; `formal-german.spec.ts` refuses it), signieren, ungültige Signatur |
| client certificate, admitted (a DNS name a client certificate carries), revocation list (of a certificate authority) | Client-Zertifikat, zugelassen, Sperrliste |
| trust anchor, project trust anchor, trust root (of a Sigstore), public Sigstore root | Vertrauensanker, Projekt-Vertrauensanker, Vertrauensbasis, öffentliche Sigstore-Vertrauensbasis |
| Verified · public, Verified · internal, Signed · signer not trusted, Signed · signer blocked, Signed · expired (the badges of a signature; the last three are the badge **Signed** with the reason after it, Q-UI-1076, Q-SIG-8370) | Verifiziert · öffentlich, Verifiziert · intern, Signiert · Signierer nicht vertrauenswürdig, Signiert · Signierer gesperrt, Signiert · abgelaufen (Badge **Signiert**, danach der Grund) |
| publisher signature, author signature, provenance attestation, publish attestation (PEP 740's and npm's word for the kind PyPI and npm declare, also in a signature's details; never "publisher attestation"), provenance file (Helm's `.prov`), attestation, SBOM, origin confirmed by registry | Herausgebersignatur, Autorensignatur, Provenienz-Attestierung, Veröffentlichungs-Attestierung, Provenienzdatei, Attestierung, SBOM, Herkunft von der Registry bestätigt |
| block a signer, blocked signer, transparency log, timestamp, keyless | Signierer sperren, gesperrter Signierer, Transparenzprotokoll, Zeitstempel, schlüssellos |
| origin (of an upload), uploaded by, fetched from, badge (of a signature) | Herkunft, hochgeladen von, geholt von, Abzeichen |
| signing identity (Quader's own), certificate request, announced (identity), previous (identity), retire (an identity), chain, trusted root (of Quader's signatures), npm key ID, receipt attestation | Signaturidentität, Zertifikatsanforderung, angekündigt, früher, außer Dienst stellen, Kette, Vertrauensbasis, npm-Schlüssel-ID, Empfangsattestierung |
| object-store connection, fill, backlog, scrub, reconciliation, storage summary, storage key | Objektspeicher-Verbindung (kurz Verbindung), Füllstand, Rückstand, Prüflauf, Abgleich, Speicherübersicht, Speicherschlüssel |
| filling, active, draining, drained, detached, retired (the states of a connection) | Wird befüllt, Aktiv, Wird geleert, Geleert, Abgekoppelt, Stillgelegt |
| technical details (a server's own text, folded under the sentence of the screen), verifier's note (of a signature) | Technische Details, Hinweis der Prüfung |
| source network (of a remote repository) | Quellnetzwerk |
| namespace (Ansible Galaxy), scope (npm), path (OCI: a path prefix of an image), the page of a name, inside (a namespace that holds another) | Namespace, Scope, Pfad, die Seite eines Namens, innerhalb |
| package ownership (enforced, off), automatic claim | Paket-Eigentümerschaft (erzwungen, aus), automatischer Claim |
| reservation (of a name prefix, R-AUTHZ-018), reserved for, lift (a reservation), name or prefix (the section Names of a repository) | Reservierung, reserviert für, aufheben, Name oder Präfix (der Abschnitt Namen) |
| tag (of a collection or a package), downloads at the upstream, signed at the upstream | Tag, Downloads beim Upstream, beim Upstream signiert |
| entry (of a collection's documentation: a module, a plugin, a role) | Eintrag |
| item (of a row of the audit log: the event of a file, a version or a decision; Q-UI-1491) | Eintrag |
| the acts of a row of the audit log: downloaded, pushed (an image, a NuGet package: the clients' word), published, uploaded, deleted, writes allowed, data keys handed (Q-UI-1491) | Heruntergeladen, Gepusht, Veröffentlicht, Hochgeladen, Gelöscht, Schreiben erlaubt, Datenschlüssel (the row of the keys of a pull: the word fits the column, Q-UI-1490); "File downloaded" is "Heruntergeladen" and "File deployed" "Bereitgestellt", the path stands beside them |
| per day (a window of a limit's figure: "GB/day", "pro Tag"; per hour and per second keep their signs, "/h", "/s") | pro Tag, /Tag (GB/Tag) |
| preview (of a rule), run (of a rule), report (a run's CSV), permanent, one-time (a rule's lifetime) | Vorschau, Lauf, Bericht, dauerhaft, einmalig |
| major version, minor version, patch level (the order conditions of a cleanup rule) | Hauptversion, Nebenversion, Patch-Stand |
