import german from '../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { TestBed } from '@angular/core/testing';
import { ciKeyErrorText, ciWarningText } from '../features/ci/ci-common';
import { ciFailureText } from '../features/ci/claim-tester';
import { mirrorErrorText } from '../features/repositories/mirror-status';
import { repositoryWarningText } from '../features/repositories/repository-warnings';
import { previewNoteText } from '../features/repositories/upstream/download-preview-dialog';
import { jobErrorText } from '../features/system/job-table';
import { valkeyReasonText } from '../features/system/system-status-model';
import { tokenName } from './access/token-table';
import { tokenWarningText } from './access/token-secret';
import { tokenScopeWarningText } from './access/token-form';
import { cliLoginScopeWarningText } from '../features/cli-login/cli-login';
import { TechnicalDetails } from './technical-details';
import { reasonText } from './ui/connection-test-words';

/** Every German target of the translation file, its placeholders as `$localize` writes them (`{$NAME}`). */
function germanTranslations(): Record<string, string> {
  const xml = (s: string): string =>
    s
      .replace(/<ph [^>]*equiv="([^"]+)"[^>]*\/>/g, '{$$$1}')
      .replace(/&lt;/g, '<')
      .replace(/&gt;/g, '>')
      .replace(/&quot;/g, '"')
      .replace(/&apos;/g, "'")
      .replace(/&amp;/g, '&');
  const unit = /<unit id="([^"]+)">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
  return Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, xml(m[2]!)]));
}

/** Every unit of the translation file: its id, its English source and its German target, as they stand in the file. */
function germanUnits(): { id: string; source: string; target: string }[] {
  const unit = /<unit id="([^"]+)">[\s\S]*?<source>([\s\S]*?)<\/source>\s*<target>([\s\S]*?)<\/target>/g;
  return [...german.matchAll(unit)].map((m) => ({ id: m[1]!, source: m[2]!, target: m[3]! }));
}

/** What the screens say of every code the server sends, as one list of [code, sentence]. */
function sentences(): [string, string][] {
  const out: [string, string][] = [];
  const add = <C extends string | null>(prefix: string, codes: readonly C[], say: (code: C) => string): void => {
    for (const c of codes) out.push([`${prefix} ${c ?? 'none'}`, say(c)]);
  };
  add(
    'repository warning',
    [
      'member_inactive',
      'no_members',
      'dependency_confusion_unprotected',
      'pattern_unscoped_only',
      'claim_overlaps',
      'reservation_names_owned',
      'reservations_inert',
      'deb_upstream_unverified',
      'rpm_expired_keys_accepted',
      'deb_expired_keys_accepted',
      'deb_expired_releases_accepted',
      'plain_http_upstream',
      'source_network_single_address',
      'mirror_unbounded',
      'public_populates_remote',
      'public_not_allowed_lowered',
    ],
    (c) => repositoryWarningText({ code: c as never, pointer: '/virtual/members/0', detail: 'the API sentence' }, ['npm-local']),
  );
  add('preview note', ['section_uncounted', 'sizes_unannounced', 'more_versions', 'size_once_stored', 'counted_on_expand'], (c) =>
    previewNoteText(c as never),
  );
  add('job error', ['job_failed', 'job_timeout', 'attempts_exhausted', 'cancelled', 'superseded', 'waiting_for_store'], (c) => jobErrorText(c as never));
  add(
    'mirror error',
    ['discovery_unavailable', 'discovery_failed', 'discovery_stalled', 'cursor_too_large', 'not_applicable', 'upstream_unavailable', 'internal', null] as const,
    mirrorErrorText,
  );
  add(
    'CI warning',
    [
      'unpinned_condition',
      'repository_template_unconstrained',
      'shared_ownership',
      'sub_pattern',
      'mutable_user_claim',
      'unguarded_template_claim',
      'write_without_event_condition',
      'unprotected_refs_allowed',
      'scope_policy_grants_not_checked',
      'derived_grants_read_only',
      'provisioning_without_environment',
      'package_patterns_hide_index',
    ],
    (c) => ciWarningText({ code: c as never, names: ['project_id'], detail: 'the API sentence' }),
  );
  add(
    'CI failure',
    [
      'no_matching_mapping',
      'fork_pipeline_refused',
      'grant_render_failed',
      'scope_malformed',
      'scope_not_granted',
      'required_claim_missing',
      'token_expired',
      'token_not_yet_valid',
      'subject_token_expires_too_soon',
      'ttl_below_minimum',
      'unknown',
    ],
    ciFailureText,
  );
  add(
    'CI key fetch',
    [
      'egress_denied',
      'timeout',
      'connection_failed',
      'tls_verification_failed',
      'trust_store_unavailable',
      'too_many_redirects',
      'insecure_redirect',
      'http_status status=502 host=gitlab.example.com',
      'http_status host=gitlab.example.com',
      'response_too_large',
      'invalid_response',
      'issuer_mismatch',
      'algorithms_not_offered',
      'no_usable_keys',
      'invalid_url',
      'unknown',
    ],
    ciKeyErrorText,
  );
  add(
    'Valkey reason',
    ['connecting', 'no_sentinel', 'timeout', 'auth_failed', 'config_error', 'unsupported', 'circuit_open', 'probe_failed', 'closed', 'foreign_installation'] as const,
    valkeyReasonText,
  );
  add('token warning', ['package_patterns_hide_index'] as const, (c) =>
    tokenWarningText({ code: c, pointer: '/scope/repositories/0', detail: 'the API sentence' }),
  );
  add('token scope warning', ['package_patterns_hide_index'] as const, (c) =>
    tokenScopeWarningText({ code: c, pointer: '/scope/repositories/0', detail: 'the API sentence' }),
  );
  add('command-line login scope warning', ['package_patterns_hide_index'] as const, (c) =>
    cliLoginScopeWarningText({ code: c, pointer: '/scope/repositories/0', detail: 'the API sentence' }),
  );
  // A name the server stores none of and the screen words from a fact of the API (Q-UI-1653): a token by its created_via.
  add('token created via', ['upload', 'npm-web-login', 'device-login', 'terraform-login'], (c) =>
    tokenName({ description: '', createdVia: c, createdAt: '2026-11-27T20:39:22Z' }),
  );
  return out;
}

describe('A server text in the screen\'s language (R-UI-214)', () => {
  it('R-UI-214 every code the server sends has a sentence of the screen, and a German one in the German build', () => {
    const english = sentences();
    expect(english.length).toBe(91);
    for (const [code, sentence] of english) {
      expect(sentence, code).not.toBe('');
      expect(sentence, code).not.toContain('the API sentence');
    }
    loadTranslations(germanTranslations());
    try {
      const inGerman = new Map(sentences());
      const untranslated = english.filter(([code, sentence]) => inGerman.get(code) === sentence).map(([code]) => code);
      expect(untranslated).toEqual([]);
      expect(inGerman.get('job error job_failed')).toBe('Der Versuch ist fehlgeschlagen.');
      expect(inGerman.get('CI warning mutable_user_claim')).toBe('Eine Bedingung auf project_id: Benutzer des CI-Systems können ihn ändern.');
    } finally {
      clearTranslations();
    }
  });

  it('R-UI-214 R-UI-288 every reason of the upstream test and every format\'s hint has a sentence of its own', () => {
    // The words of a connection test are a table read when the module loads, so their German stands in messages.de.xlf, which
    // make web-i18n-check holds complete; here each reason is held to a sentence of its own, not the general failure.
    const general = reasonText('a_reason_without_words');
    const codes = [
      'offline',
      'upstream_secret_unavailable',
      'source_network_unavailable',
      'upstream_server_error',
      'too_many_redirects',
      'insecure_redirect',
      'foreign_redirect',
      'foreign_host_denied',
      'login_required',
      'credential_refused',
      'credential_withheld',
      'token_service_invalid',
      'token_service_not_allowed',
      'token_service_insecure',
      'token_service_failed',
      'probe_not_found',
      'probe_error',
      'ansible_api_root_expected',
      'nuget_service_index_expected',
      'nuget_service_index_incomplete',
      'npm_registry_expected',
      'oci_registry_expected',
      'pypi_simple_index_expected',
      'helm_index_expected',
      'helm_index_unreadable',
      'go_proxy_expected',
      'go_proxy_private',
      'maven_repository_expected',
      'maven_probe_absent',
      'cargo_sparse_index_expected',
      'cargo_git_index',
      'cargo_config_unreadable',
      'composer_web_page',
      'composer_v1_only',
      'composer_root_unreadable',
      'rubygems_web_page',
      'rubygems_no_compact_index',
      'rubygems_index_unreadable',
      'rubygems_index_host_unreadable',
      'conda_shard_index_unreadable',
      'conda_host_not_allowed',
      'conda_shard_absent',
      'conda_classic_index_unreadable',
      'pub_hosted_url_expected',
      'pub_probe_package_absent',
      'pub_listing_unreadable',
      'pub_archive_host_not_allowed',
      'conan_web_page',
      'conan_no_capabilities',
      'conan_no_revisions',
      'deb_upstream_signature_invalid',
      'deb_release_invalid',
      'valid_until_passed',
      'nothing_signed_asked',
      'response_too_large',
      'server_busy',
    ];
    const said = codes.filter((c) => reasonText(c) === general);
    expect(said).toEqual([]);
    expect(new Set(codes.map((c) => reasonText(c))).size).toBe(codes.length);
  });

  it('R-UI-268 no screen text says the configuration without Helm', () => {
    // A text that marks a value of the chart says "Helm configuration" ("Helm-Konfiguration"), never the configuration, its file or
    // the Helm values. Allowed: a screen's text about a runtime setting or an object's own settings; an allowed unit that leaves the
    // file leaves this list too.
    const allowed = new Set([
      'general.mode.confirm-1', // every change of the runtime configuration
      'pkg.config.held', // an image's configuration
      'pkg.config.hidden',
      'pkg.config.not-read',
      'pkg.config.too-large',
      'pkg.config.invalid',
    ]);
    const english = /\bthe configuration\b|configuration file|Helm values|installation's configuration|system configuration/i;
    const inGerman = /Helm-Values|Helm-Werte|Konfigurationsdatei|Konfiguration der Installation|Systemkonfiguration/;
    const plain = (s: string): string => s.replace(/<[^>]*>/g, ' ').replace(/&apos;/g, "'");
    const units = germanUnits();
    const found = units.filter((u) => !allowed.has(u.id) && (english.test(plain(u.source)) || inGerman.test(plain(u.target)))).map((u) => u.id);
    expect(found).toEqual([]);
    const ids = new Set(units.map((u) => u.id));
    expect([...allowed].filter((id) => !ids.has(id))).toEqual([]);
  });

  it('R-UI-214 technical details are folded, English, not translated, and show the text as it came with its code', async () => {
    const fixture = TestBed.createComponent(TechnicalDetails);
    fixture.componentRef.setInput('text', 'dial tcp: lookup registry.example.org: no such host');
    fixture.componentRef.setInput('code', 'dns_error');
    await fixture.whenStable();
    const root = fixture.nativeElement as HTMLElement;
    const toggle = root.querySelector('button')!;
    expect(toggle.textContent).toContain('Technical details');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    const raw = root.querySelector('[data-testid="technical-details"]')!;
    expect(raw.textContent).toBe('dial tcp: lookup registry.example.org: no such host dns_error');
    expect(raw.querySelector('code')?.textContent).toBe('dns_error');
    expect(raw.getAttribute('lang')).toBe('en');
    expect(raw.getAttribute('translate')).toBe('no');
  });
});
