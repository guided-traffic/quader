import german from '../../../locale/messages.de.xlf' with { loader: 'text' };
import { clearTranslations, loadTranslations } from '@angular/localize';
import { Component, signal } from '@angular/core';
import { SignatureBadgeState, SignatureEntry, SignatureOrigin, SignatureUntrustedReason } from '../../api/signatures-api';
import { FakeRepositoriesApi, GENERIC_FORMAT, OCI_FORMAT } from '../../api/testing/fakes-catalog';
import { FormatDescriptor, RepositoriesApi } from '../../api/repositories-api';
import { issuedNpmEntry, issuedReceiptEntry, repositoryReport, sigstoreEntry } from '../../api/testing/fakes-signatures';
import { expectAccessible, renderScreen, text } from '../../testing/screen';
import { SignatureBadge } from '../../views/signatures/signature-badge';
import { SignatureReport, SignatureReportView } from '../../views/signatures/signature-report';
import {
  attestationType,
  certificateWords,
  entryBadgeState,
  entryKind,
  entrySentence,
  knownKindsSentence,
  originParts,
  schemeWords,
  signatureBadge,
  signatureStateSentence,
  signatureStateWord,
  unsupportedWords,
} from '../../views/signatures/signature-words';

@Component({
  selector: 'quader-badge-host',
  imports: [SignatureBadge],
  template: `<quader-signature-badge [state]="state()" [reason]="reason()" [stale]="stale()" />`,
})
class BadgeHost {
  readonly state = signal<SignatureBadgeState | null>(null);
  readonly reason = signal<SignatureUntrustedReason | undefined>(undefined);
  readonly stale = signal(false);
}

@Component({
  selector: 'quader-report-host',
  imports: [SignatureReport],
  template: `<quader-signature-report [report]="report()" [format]="format()" />`,
})
class ReportHost {
  readonly report = signal<SignatureReportView>(repositoryReport());
  readonly format = signal('oci');
}

async function badge(state: SignatureBadgeState | null, stale = false, reason?: SignatureUntrustedReason) {
  const r = await renderScreen(BadgeHost);
  r.fixture.componentInstance.state.set(state);
  r.fixture.componentInstance.reason.set(reason);
  r.fixture.componentInstance.stale.set(stale);
  r.fixture.detectChanges();
  return r.root.querySelector<HTMLElement>('[data-testid="signature-badge"]');
}

async function report(view: SignatureReportView, format = 'oci', formats: readonly FormatDescriptor[] = [OCI_FORMAT]) {
  const r = await renderScreen(ReportHost, {
    setup: (get) => {
      (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = formats;
    },
  });
  r.fixture.componentInstance.report.set(view);
  r.fixture.componentInstance.format.set(format);
  r.fixture.detectChanges();
  await r.fixture.whenStable();
  r.fixture.detectChanges();
  return r.root;
}

describe('The badge of the signatures (R-SIG-009, R-SIG-035)', () => {
  it('R-SIG-035 each of the four states renders its words and its shield; green only for the verified ones, red for an invalid one', async () => {
    const cases: [SignatureBadgeState, SignatureUntrustedReason | undefined, string, string | null, string, string][] = [
      ['verified_public', undefined, 'Verified · public', null, 'gpp_good', 'badge ok'],
      ['verified_internal', undefined, 'Verified · internal', null, 'gpp_good', 'badge ok'],
      ['untrusted', 'signer_unknown', 'Signed', 'signer not trusted', 'shield', 'badge'],
      ['untrusted', 'signer_blocked', 'Signed', 'signer blocked', 'shield', 'badge'],
      ['untrusted', 'expired', 'Signed', 'expired', 'shield', 'badge'],
      ['invalid', undefined, 'Invalid signature', null, 'gpp_bad', 'badge bad'],
    ];
    for (const [state, reason, word, note, icon, cls] of cases) {
      const b = await badge(state, false, reason);
      expect(text(b!)).toBe(`${icon}${word}`);
      expect([...b!.classList].sort().join(' ')).toBe(cls.split(' ').sort().join(' '));
      expect(b!.getAttribute('data-state')).toBe(state);
      const after = b!.parentElement!.querySelector('[data-testid="signature-note"]');
      expect(after ? text(after) : null).toBe(note);
    }
  });

  it('R-SIG-035 R-UI-171 the untrusted state keeps its badge short and says the rest after it, as text that may wrap; a fact says the whole words', () => {
    const look = signatureBadge('untrusted', 'signer_unknown')!;
    expect(look.word).toBe('Signed');
    expect(look.note).toBe('signer not trusted');
    expect(look.words).toBe('Signed · signer not trusted');
    expect(signatureStateWord('untrusted', 'signer_unknown')).toBe('Signed · signer not trusted');
    expect(signatureStateWord('untrusted', 'signer_blocked')).toBe('Signed · signer blocked');
    expect(signatureStateWord('untrusted', 'expired')).toBe('Signed · expired');
    expect(signatureStateWord('verified_public', null)).toBe('Verified · public');
  });

  it('R-SIG-035 R-UI-110 parted, a verified state puts its verdict on the badge and its scope after it; its whole words stay the fact', () => {
    expect(signatureBadge('verified_public', null, true)).toEqual({ word: 'Verified', note: 'public', words: 'Verified · public', icon: 'gpp_good', tone: 'ok' });
    expect(signatureBadge('verified_internal', null, true)).toMatchObject({ word: 'Verified', note: 'internal', words: 'Verified · internal' });
    // Only a verified state parts: the others keep their badge.
    expect(signatureBadge('invalid', null, true)).toEqual(signatureBadge('invalid', null));
    expect(signatureBadge('untrusted', 'expired', true)).toEqual(signatureBadge('untrusted', 'expired'));
  });

  it('R-SIG-009 the four states without a badge draw nothing', async () => {
    for (const state of ['not_checked', 'check_failed', 'unsupported', 'none'] as const) {
      expect(await badge(state)).toBeNull();
    }
    expect(await badge(null)).toBeNull();
  });

  it('R-SIG-009 a signature whose check failed is said to have failed, not to wait for its check', () => {
    expect(signatureStateWord('not_checked', null)).toBe('Not checked yet');
    expect(signatureStateWord('check_failed', null)).toBe('Could not be checked');
    expect(signatureStateSentence('check_failed', null)).toBe('A signature was found, but its check failed. Quader tries again every day.');
    const entry = (state: 'pending' | 'failed') => entrySentence(sigstoreEntry({ state, trust: null }));
    expect(entry('pending')).toBe('Not checked yet.');
    expect(entry('failed')).toBe('The check of this signature failed. Quader tries again every day.');
  });

  it('R-SIG-012 a stale badge says that the trust is being recomputed', async () => {
    const b = await badge('verified_internal', true);
    expect(b!.getAttribute('title')).toBe('Trust is being recomputed after a change of trust anchors.');
  });
});

describe('The details of the signatures (R-SIG-035)', () => {
  /** The texts under root that hold a middle dot; `.dot-separated` draws its own, which is no text. */
  const dots = (root: Element): string[] =>
    [root, ...root.querySelectorAll('*')].flatMap((e) => [...e.childNodes]).filter((n) => n.nodeType === Node.TEXT_NODE && n.textContent!.includes('·')).map((n) => n.textContent!);
  const facts = (root: Element, line: string): string[] => [...root.querySelectorAll(`${line} .dot-separated > *`)].map((e) => text(e));

  it('R-SIG-035 R-SIG-010 lists a keyless signature with its kind, identity, time proof, certificate, anchor, CI job and the origin, and passes axe', async () => {
    const root = await report(repositoryReport());
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toContain('Verified · internal');
    const entry = text(root.querySelector('[data-testid="signature-entry"]')!);
    expect(entry).toContain('Publisher signature · Sigstore, keyless');
    expect(entry).toContain('The signature matches the content. A trust anchor knows the signer.');
    expect(entry).toContain('https://gitlab.example.com/platform/portal//.gitlab-ci.yml@refs/heads/main');
    expect(entry).toContain('proven by the transparency log');
    expect(entry).toContain('valid for 10 minutes at signing; covered by the log entry');
    expect(facts(root, '[data-testid="signature-entry"]').join('|')).toContain('Company Sigstore|Added by an administrator');
    expect(entry).toContain('https://gitlab.example.com/platform/portal · refs/heads/main');
    expect(root.querySelector<HTMLAnchorElement>('a[download]')!.getAttribute('href')).toMatch(/^\/api\/v1\/signatures\/objects\//);
    expect(text(root.querySelector('[data-testid="signature-origin"]')!)).toContain('Uploaded by priya');
    await expectAccessible(root);
  });

  it('R-SIG-035 R-UI-173 the facts of the origin stand in the one container that keeps a dot off a line\'s start', async () => {
    const view = repositoryReport();
    const from = (ci: SignatureOrigin['ci']) => report({ ...view, origin: { ...view.origin!, principalKind: 'ci', principalName: null, ci } });
    const line = '[data-testid="signature-origin"]';
    let root = await from({ repositoryPath: 'platform/portal', ref: 'main', runId: '88231', refProtected: true });
    expect(dots(root.querySelector(line)!)).toEqual([]);
    expect(facts(root, `${line} dd > `).slice(0, 3)).toEqual(['Uploaded by CI job platform/portal', 'main', 'run 88231']);
    expect(facts(root, `${line} .sig-line`)).toEqual(['protected ref']);
    root = await from({ repositoryPath: 'platform/portal', ref: 'main', refProtected: false, jobId: '4711', sha: 'a'.repeat(40), issuer: 'https://gitlab.example.com' });
    expect(dots(root.querySelector(line)!)).toEqual([]);
    const parts = facts(root, `${line} .sig-line`);
    expect([parts[0], parts[1], parts[3]]).toEqual(['ref not protected', 'job 4711', 'https://gitlab.example.com']);
    expect(parts[2]).toMatch(/^commit/);
    // A pipeline that told none of them has no second line, not an empty one.
    root = await from({ repositoryPath: 'platform/portal' });
    expect(root.querySelector(`${line} .sig-line`)).toBeNull();
  });

  it('R-SIG-083 an attestation held to its publisher shows Published from with the repository linked, its identity and statement in the technical details; passes axe', async () => {
    const attestation = sigstoreEntry({
      scheme: 'pep740',
      identity: 'https://github.com/acme/tools/.github/workflows/release.yml@refs/tags/v4.0.0',
      oidcIssuer: 'https://token.actions.githubusercontent.com',
      publisher: { kind: 'GitHub', repository: 'acme/tools', workflow: 'release.yml', environment: 'pypi', claims: {} },
      statementSubjects: ['tools-4.0.0-py3-none-any.whl'],
    });
    const root = await report(repositoryReport({ signatures: [attestation] }), 'pypi');
    const entry = root.querySelector('[data-testid="signature-entry"]')!;
    expect(text(entry.querySelector('.sig-kind')!)).toContain('Publish attestation · PEP 740');
    expect(text(entry.querySelector('.sig-sentence')!)).toBe('Signed by the workflow its publisher names. A trust anchor knows the signer.');
    const from = entry.querySelector('[data-testid="signature-published-from"]')!;
    expect(text(from.previousElementSibling!)).toBe('Published from');
    expect(text(from)).toContain('GitHub · acme/tools · workflow release.yml');
    const link = from.querySelector<HTMLAnchorElement>('a')!;
    expect(link.getAttribute('href')).toBe('https://github.com/acme/tools');
    expect(link.getAttribute('rel')).toBe('nofollow noopener noreferrer');
    // The identity and the issuer are technical details (R-UI-283): no fact of the main list names them.
    const main = [...entry.querySelectorAll(':scope > dl.facts > dt')].map((dt) => text(dt));
    expect(main).not.toContain('Identity');
    expect(main).not.toContain('Issuer');
    const technical = text(entry.querySelector('.sig-technical')!);
    expect(technical).toContain('https://github.com/acme/tools/.github/workflows/release.yml@refs/tags/v4.0.0');
    expect(text(entry.querySelector('[data-testid="signature-statement"]')!)).toBe('kind: GitHubrepository: acme/toolsworkflow: release.ymlenvironment: pypi');
    expect(technical).toContain('tools-4.0.0-py3-none-any.whl');
    await expectAccessible(root);
  });

  it('R-SIG-083 an attestation held to another publisher names the certificate\'s identity as text, never markup', async () => {
    const identity = '<b>https://github.com/fork/tools/.github/workflows/nightly.yml@refs/heads/main</b>';
    const mismatch = sigstoreEntry({
      scheme: 'pep740',
      state: 'invalid',
      reason: 'publisher_mismatch',
      trust: null,
      identity,
      publisher: { kind: 'GitHub', repository: 'acme/tools', workflow: 'release.yml' },
    });
    const root = await report(repositoryReport({ state: 'invalid', signatures: [mismatch] }), 'pypi');
    const entry = root.querySelector('[data-testid="signature-entry"]')!;
    expect(text(entry.querySelector('.sig-sentence')!)).toBe(`Signed by ${identity}, not by the publisher this package names.`);
    expect(entry.querySelector('b')).toBeNull();
    expect(text(entry.querySelector('.sig-kind')!)).toContain('Invalid signature');
  });

  it('R-SIG-083 an artifact whose attestation names a publisher Quader does not compare says so, not that the scheme is unsupported', async () => {
    const unknown = sigstoreEntry({ scheme: 'pep740', state: 'unsupported', reason: 'publisher_unknown', trust: null, publisher: { kind: 'ActiveState' } });
    const root = await report(repositoryReport({ state: 'unsupported', signatures: [unknown] }), 'pypi');
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toBe(
      'Publisher not compared. Its attestation names a publisher of a kind Quader does not compare, so it carries no badge.',
    );
    expect(text(root.querySelector('[data-testid="signature-published-from"]')!)).toBe('ActiveState');
  });

  /** A gem's signature over SHA-1, as the check of gem-x509 records it (formats/rubygems.md R-GEMS-027). */
  const weakGem = (over: Partial<SignatureEntry> = {}) =>
    sigstoreEntry({
      scheme: 'gem-x509',
      state: 'unsupported',
      reason: 'weak_algorithm',
      trust: null,
      signer: 'CN=dev, DC=example, DC=com',
      identity: 'dev@example.com',
      oidcIssuer: undefined,
      ci: undefined,
      algorithm: 'RSA 2048',
      hashAlgorithm: 'SHA-1',
      ...over,
    });

  it('R-SIG-035 a signature with a weak algorithm says so, at the artifact and at its entry, and no hash as its name; passes axe', async () => {
    const root = await report(repositoryReport({ state: 'unsupported', signatures: [weakGem()] }), 'rubygems');
    const state = root.querySelector('[data-testid="signature-state"]')!;
    expect(text(state)).toBe('Weak signature algorithm. Its signature is made with a weak algorithm, which Quader does not accept, so it carries no badge.');
    expect(state.querySelector('[data-testid="signature-badge"]')).toBeNull();
    const entry = root.querySelector('[data-testid="signature-entry"]')!;
    expect(text(entry.querySelector('.sig-sentence')!)).toBe(
      'Quader does not accept this signature: it relies on a key or a hash algorithm that is too weak to trust.',
    );
    expect(entry.querySelector('[data-testid="signature-badge"]')).toBeNull();
    await expectAccessible(root);
  });

  it('R-SIG-035 the words name the weak algorithm, or the files left uncovered, only where every signature that gives the state has that reason', () => {
    const unread = weakGem({ scheme: 'unknown', reason: 'scheme_unknown' });
    const uncovered = weakGem({ scheme: 'openpgp', reason: 'content_uncovered' });
    const weak = 'Weak signature algorithm';
    const cases: [string, readonly SignatureEntry[], string][] = [
      ['one weak signature', [weakGem()], weak],
      ['two weak ones, of the publisher and of the build', [weakGem(), weakGem({ role: 'provenance' })], weak],
      ['a weak one beside a scheme Quader does not read', [weakGem(), unread], 'Scheme not supported'],
      ['a weak one beside an object that does not parse', [weakGem(), weakGem({ state: 'malformed', reason: null })], 'Scheme not supported'],
      ["a weak one beside a registry's of an unread version", [weakGem(), weakGem({ role: 'registry', reason: 'version_unsupported' })], weak],
      ['files the signature does not cover', [uncovered], 'Not verified: files without a signature'],
      ['one that covers not every file beside a weak one', [uncovered, weakGem()], 'Scheme not supported'],
      ['an unread scheme', [unread], 'Scheme not supported'],
      ['a publisher Quader does not compare beside a weak one', [weakGem(), weakGem({ reason: 'publisher_unknown' })], 'Publisher not compared'],
      ['no signature listed', [], 'Scheme not supported'],
    ];
    for (const [name, signatures, word] of cases) expect(unsupportedWords(signatures).word, name).toBe(word);
    expect(entrySentence(uncovered)).toBe('Not verified: the artifact holds files this signature does not cover.');
  });

  it('R-SIG-030 a covering release says why its signature is not accepted', async () => {
    const covering = { release: 'dists/squeeze/Release', suite: 'squeeze', date: '2016-02-29T00:00:00Z', state: 'unsupported' as const };
    let root = await report(repositoryReport({ state: 'none', signatures: [], covering: [{ ...covering, signatures: [weakGem({ scheme: 'openpgp' })] }] }), 'deb');
    expect(text(root.querySelector('[data-testid="signature-covering"]')!)).toContain('Weak signature algorithm');
    root = await report(repositoryReport({ state: 'none', signatures: [], covering: [{ ...covering, signatures: [weakGem({ reason: 'version_unsupported' })] }] }), 'deb');
    expect(text(root.querySelector('[data-testid="signature-covering"]')!)).toContain('Not verified: unknown version');
  });

  it('R-SIG-035 a signature carries text, never markup', async () => {
    const root = await report(repositoryReport({ signatures: [sigstoreEntry({ signer: '<img src=x onerror=alert(1)>CN=Evil' })] }));
    expect(root.querySelector('img')).toBeNull();
    expect(text(root)).toContain('<img src=x onerror=alert(1)>CN=Evil');
  });

  it('R-SIG-020 a blocked signer shows the block\'s date and reason instead of the sentence', async () => {
    const blocked = sigstoreEntry({
      trust: { state: 'blocked', anchors: [], block: { id: 3, kind: 'fingerprint', reason: 'The key was copied.', createdAt: '2026-11-21T09:30:00Z' }, computedAt: '2026-11-21T09:31:00Z', stale: false },
    });
    const root = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_blocked', signatures: [blocked] }));
    expect(text(root.querySelector('[data-testid="signature-block"]')!)).toContain('Blocked by an administrator on 21.11.2026 (Sat.): The key was copied.');
    expect(text(root.querySelector('[data-testid="signature-entry"] [data-testid="signature-badge"]')!)).toContain('Signed');
    expect(text(root.querySelector('[data-testid="signature-entry"] [data-testid="signature-note"]')!)).toBe('signer blocked');
    // The badge's sentence names the block that decides it, not that no anchor knows the signer; the words after the badge end with a
    // full stop before it.
    const state = text(root.querySelector('[data-testid="signature-state"]')!);
    expect(text(root.querySelector('[data-testid="signature-state"] [data-testid="signature-note"]')!)).toBe('signer blocked.');
    expect(state).toContain('The signature matches the content, but an administrator blocked its signer on 21.11.2026 (Sat.): The key was copied.');
    expect(state).not.toContain('No trust anchor knows this signer');
    // The block was lifted and the trust not computed again: no date, and still no word of an unknown signer.
    const lifted = sigstoreEntry({ trust: { ...blocked.trust!, block: null } });
    const after = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_blocked', signatures: [lifted] }));
    expect(text(after.querySelector('[data-testid="signature-state"]')!)).toContain('An administrator blocked this signer.');
    expect(text(after.querySelector('.sig-sentence')!)).toBe('An administrator blocked this signer.');
  });

  it('R-SIG-020 R-SIG-035 a blocked signature says that it matches the content only where a key checked it', async () => {
    const trust = { state: 'blocked' as const, anchors: [], computedAt: '2026-11-21T09:31:00Z', stale: false };
    const block = (id: number, reason: string) => ({ id, kind: 'fingerprint' as const, reason, createdAt: '2026-11-21T09:30:00Z' });
    const unmatched = sigstoreEntry({ id: 21, state: 'no_key', trust: { ...trust, block: block(3, 'The key was copied.') } });
    const alone = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_blocked', signatures: [unmatched] }));
    const state = text(alone.querySelector('[data-testid="signature-state"]')!);
    expect(state).toContain('An administrator blocked the signer of this signature on 21.11.2026 (Sat.): The key was copied.');
    expect(state).not.toContain('matches the content');
    await expectAccessible(alone);
    // Beside a blocked signature a key checked, that one's block and its match are named, whichever stands first.
    const matched = sigstoreEntry({ id: 22, trust: { ...trust, block: block(4, 'The account was taken over.') } });
    const both = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_blocked', signatures: [unmatched, matched] }));
    expect(text(both.querySelector('[data-testid="signature-blocked-sentence"]')!)).toBe(
      'The signature matches the content, but an administrator blocked its signer on 21.11.2026 (Sat.): The account was taken over.',
    );
  });

  it('R-SIG-020 a reader the reason is not told reads that the signer is blocked and since when', async () => {
    const block = { id: 3, kind: 'fingerprint' as const, reason: null, createdAt: '2026-11-21T09:30:00Z' };
    const trust = { state: 'blocked' as const, anchors: [], block, computedAt: '2026-11-21T09:31:00Z', stale: false };
    for (const [state, sentence] of [
      ['valid', 'The signature matches the content, but an administrator blocked its signer on 21.11.2026 (Sat.).'],
      ['no_key', 'An administrator blocked the signer of this signature on 21.11.2026 (Sat.).'],
    ] as const) {
      const root = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_blocked', signatures: [sigstoreEntry({ state, trust })] }));
      expect(text(root.querySelector('[data-testid="signature-blocked-sentence"]')!)).toBe(sentence);
      expect(text(root.querySelector('[data-testid="signature-block"]')!)).toBe('Blocked by an administrator on 21.11.2026 (Sat.).');
    }
  });

  it('R-SIG-007 a signature past the end date its signer set reads expired, whichever anchor knows its signer', async () => {
    const block = { id: 3, kind: 'fingerprint' as const, reason: 'The key was copied.', createdAt: '2026-11-21T09:30:00Z' };
    const trust = { anchors: [{ id: 7, title: 'Company CA', scope: 'installation' as const }], computedAt: '2026-11-21T09:31:00Z', stale: false };
    const expired = sigstoreEntry({ scheme: 'notation-jws', expiry: '2026-11-22T08:00:00Z', trust: { ...trust, state: 'expired', block: null } });
    const root = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'expired', signatures: [expired] }));
    const sentence = 'The signature matches the content but has expired: it is past the end date its signer set.';
    const state = text(root.querySelector('[data-testid="signature-state"]')!);
    expect(state).toContain('expired.');
    expect(state).toContain(sentence);
    expect(state).not.toContain('signer not trusted');
    expect(state).not.toContain('No trust anchor knows this signer');
    const entry = root.querySelector('[data-testid="signature-entry"]')!;
    expect(text(entry.querySelector('[data-testid="signature-note"]')!)).toBe('expired');
    expect(text(entry.querySelector('.sig-sentence')!)).toBe(sentence);
    expect(text(entry.querySelector('[data-testid="signature-expiry"]')!)).toContain('set by the signer');
    // Beside a signer no anchor knows, the badge says that; beside a blocked one, the block decides.
    const unknown = sigstoreEntry({ id: 12, trust: { ...trust, anchors: [], state: 'untrusted', block: null } });
    const beside = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_unknown', signatures: [expired, unknown] }));
    expect(text(beside.querySelector('[data-testid="signature-state"]')!)).toContain('No trust anchor knows this signer.');
    const blocked = sigstoreEntry({ id: 13, trust: { ...trust, state: 'blocked', block } });
    const both = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_blocked', signatures: [expired, blocked] }));
    expect(text(both.querySelector('[data-testid="signature-blocked-sentence"]')!)).toContain('The key was copied.');
  });

  it('R-SIG-007 the end date of a signature that has not passed stands beside its sentence', async () => {
    const root = await report(repositoryReport({ signatures: [sigstoreEntry({ scheme: 'notation-jws', expiry: '2031-01-01T00:00:00Z' })] }));
    expect(text(root.querySelector('[data-testid="signature-entry"] .sig-sentence')!)).toBe('The signature matches the content. A trust anchor knows the signer.');
    expect(root.querySelector('[data-testid="signature-expiry"] time')!.getAttribute('datetime')).toBe('2031-01-01T00:00:00Z');
  });

  it('R-SIG-020 an untrusted signer beside a blocked one keeps the sentence that no anchor knows it', async () => {
    const block = { id: 3, kind: 'fingerprint' as const, reason: 'The key was copied.', createdAt: '2026-11-21T09:30:00Z' };
    const blocked = sigstoreEntry({ trust: { state: 'blocked', anchors: [], block, computedAt: '2026-11-21T09:31:00Z', stale: false } });
    const unknown = sigstoreEntry({ id: 12, trust: { state: 'untrusted', anchors: [], block: null, computedAt: '2026-11-21T09:31:00Z', stale: false } });
    const root = await report(repositoryReport({ state: 'untrusted', untrustedReason: 'signer_unknown', signatures: [blocked, unknown] }));
    expect(root.querySelector('[data-testid="signature-blocked-sentence"]')).toBeNull();
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toContain('No trust anchor knows this signer.');
  });

  it('R-SIG-056 Quader\'s own npm signature reads as this installation\'s origin by its signing identity, never as a signer no anchor knows, and carries no badge', async () => {
    const root = await report(repositoryReport({ repository: 'web/npm-local', signatures: [sigstoreEntry(), issuedNpmEntry()] }), 'npm');
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toContain('Verified · internal');
    const entries = [...root.querySelectorAll<HTMLElement>('[data-testid="signature-entry"]')];
    const own = entries.find((e) => text(e).includes('Origin confirmed by registry · this installation'));
    expect(own).toBeDefined();
    expect(text(own!)).not.toContain('Publisher signature');
    expect(text(own!)).not.toContain('No trust anchor knows this signer');
    // The identity by its common name; its fingerprint and npm key ID behind the button (R-UI-283).
    expect(text(own!)).toContain('Signing identityQuader signing');
    expect(own!.querySelector('quader-hash-details button')?.getAttribute('aria-label')).toBe('Fingerprints of Quader signing');
    expect(text(own!)).toContain("by this installation's signing identity");
    expect(own!.querySelector('[data-testid="signature-badge"]')).toBeNull();
  });

  it('R-SIG-056 a retired identity\'s npm signature says it is no longer served and what follows', async () => {
    const retired = issuedNpmEntry({ issuedBy: { identity: 2, subject: 'CN=Quader signing', fingerprint: 'ab'.repeat(32), state: 'retired' } });
    const root = await report(repositoryReport({ state: 'none', signatures: [retired], origin: null }), 'npm');
    expect(text(root.querySelector('[data-testid="signature-entry"]')!)).toContain('an administrator retired, so npm no longer gets it');
    // Q-SIG-235: a list that holds this installation's own signature is not headed "No signature found".
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toBe(
      'No signature of the publisher. What is listed below confirms where the artifact was published or received, not who built it.',
    );
  });

  it('R-SIG-056 Quader\'s receipt stands under Attestations with its issue time, its malware state, where it is served and its download; no badge; passes axe', async () => {
    const sbom = sigstoreEntry({ id: 12, role: 'attestation', type: 'https://spdx.dev/Document', size: 18200 });
    const r = await report(repositoryReport({ attestations: [issuedReceiptEntry(), sbom] }));
    const receipt = r.querySelector<HTMLElement>('[data-testid="signature-receipt"]')!;
    expect(text(receipt)).toContain('Receipt attestation by this installation');
    expect(text(receipt)).toContain('Issued');
    expect(text(receipt.querySelector('[data-testid="signature-receipt-malware"]')!)).toContain('No malware found');
    expect(text(receipt.querySelector('[data-testid="signature-receipt-served"]')!)).toContain('As a referrer of the image');
    expect(receipt.querySelector('[data-testid="signature-badge"]')).toBeNull();
    expect(text(receipt)).not.toContain('No trust anchor knows');
    const download = [...receipt.querySelectorAll<HTMLAnchorElement>('a')].find((a) => text(a) === 'Download attestation');
    expect(download?.getAttribute('href')).toBe('/api/v1/projects/web/repositories/docker-local/attestation?path=portal%2Fweb%2F_manifests%2Fsha256%3Aab12');
    // The rest of the statement is one fold further: the origin, the vulnerabilities, the signatures it names.
    expect(text(receipt)).toContain('Grade A, 2 open findings');
    expect(text(receipt)).toContain('Provenance attestation · matched the content');
    // The others keep their table, under the heading of both.
    expect(text(r.querySelector('.sig-attestations table')!)).toContain('https://spdx.dev/Document');
    expect(text(r.querySelector('.sig-attestations table')!)).not.toContain('receipt-attestation-v1');
    expect([...r.querySelectorAll('.sig-heading')].map(text)).toContain('Attestations and SBOMs');
    await expectAccessible(r);
  });

  it('R-SIG-056 a receipt that waits for the checks is named under Attestations until it is listed; passes axe', async () => {
    let r = await report(repositoryReport({ receiptPending: true }));
    expect([...r.querySelectorAll('.sig-heading')].map(text)).toEqual(['Attestations']);
    expect(text(r.querySelector('[data-testid="signature-receipt-pending"]')!)).toBe(
      "This installation's receipt follows once the checks of the artifact have answered.",
    );
    await expectAccessible(r);
    r = await report(repositoryReport({ receiptPending: true, attestations: [issuedReceiptEntry()] }));
    expect(r.querySelector('[data-testid="signature-receipt-pending"]')).toBeNull();
    r = await report(repositoryReport());
    expect(r.querySelector('[data-testid="signature-receipt-pending"]')).toBeNull();
    expect(r.querySelectorAll('.sig-heading').length).toBe(0);
  });

  it('R-SIG-056 an image\'s receipt served through the API names why; a retired identity\'s offers no download; a receipt alone is headed Attestations', async () => {
    const hidden = issuedReceiptEntry({ servedAs: 'api', servedReason: 'hides_signature' });
    let r = await report(repositoryReport({ attestations: [hidden] }));
    expect(text(r.querySelector('[data-testid="signature-receipt-served"]')!)).toBe(
      'Through the API The image carries an older cosign signature, which cosign stops reading once a referrer stands beside it.',
    );
    expect([...r.querySelectorAll('.sig-heading')].map(text)).toEqual(['Attestations']);
    expect(r.querySelector('.sig-attestations')).toBeNull();

    const pending = issuedReceiptEntry({
      issuedBy: { identity: 2, subject: 'CN=Quader signing', fingerprint: 'ab'.repeat(32), state: 'retired' },
      attestation: { ...issuedReceiptEntry().attestation!, malware: { state: 'pending', released: false } },
    });
    r = await report(repositoryReport({ attestations: [pending] }));
    const receipt = r.querySelector<HTMLElement>('[data-testid="signature-receipt"]')!;
    expect(text(receipt)).toContain('an administrator retired, so it is no longer served');
    expect(text(receipt.querySelector('[data-testid="signature-receipt-malware"]')!)).toBe('No verdict yet when it was issued');
    expect([...receipt.querySelectorAll('a')].some((a) => text(a) === 'Download attestation')).toBe(false);
  });

  it('R-SIG-009 no signature names the kinds the format knows', async () => {
    const root = await report(repositoryReport({ state: 'none', signatures: [], origin: null }));
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toBe(
      'No signature. No signature found. Signatures this format knows: Notation, Sigstore bundle, cosign signature, provenance attestation.',
    );
  });

  // Q-SIG-530: no word says "no signature" above a registry's signature, this installation's own or a receipt. A format without a kind
  // of the publisher (Open VSX: its registry's signature alone; Go: the receipt alone) and one with kinds (npm), a few objects each.
  const vsx: FormatDescriptor = { ...GENERIC_FORMAT, name: 'vsx', signatureKinds: [{ name: 'Open VSX registry signature', role: 'registry' }] };
  const goModules: FormatDescriptor = { ...GENERIC_FORMAT, name: 'go', signatureKinds: [] };
  const npm: FormatDescriptor = {
    ...GENERIC_FORMAT,
    name: 'npm',
    signatureKinds: [
      { name: 'registry signature', role: 'registry' },
      { name: 'provenance attestation', role: 'provenance' },
      { name: 'publish attestation', role: 'registry' },
    ],
  };
  const openVsx = sigstoreEntry({
    id: 41, role: 'registry', scheme: 'openvsx-ed25519', trust: null, identity: undefined, oidcIssuer: undefined, ci: undefined, timeProof: undefined,
  });
  const npmjs = sigstoreEntry({ id: 42, role: 'registry', scheme: 'npm-registry', trust: null, identity: undefined, oidcIssuer: undefined, ci: undefined });
  const listed = 'No signature of the publisher. What is listed below confirms where the artifact was published or received, not who built it.';

  it('R-SIG-009 a format without a kind of the publisher says so without denying the registry signature or the receipt listed below', async () => {
    let root = await report(repositoryReport({ state: 'none', signatures: [openVsx], origin: null }), 'vsx', [vsx]);
    let state = text(root.querySelector('[data-testid="signature-state"]')!);
    expect(state).toBe(`${listed} This format has no signatures of the publisher.`);
    expect(state).not.toMatch(/No signature\.|no signatures\./);
    // The entry says what its check found, as the file's fact does, never that the registry is a signer no anchor trusts (Q-UI-2590).
    const kind = (): string => text(root.querySelector('[data-testid="signature-entry"] .sig-kind')!);
    expect(kind()).toContain('Origin confirmed by registry');
    expect(kind()).toContain('Registry signature verified');
    expect(root.querySelector('[data-testid="signature-registry-entry"].ok')).not.toBeNull();
    expect(text(root.querySelector('[data-testid="signature-entry"]')!)).not.toContain('signer not trusted');
    expect(text(root.querySelector('[data-testid="signature-entry"] .sig-sentence')!)).toBe('The signature matches the content.');
    root = await report(repositoryReport({ state: 'none', signatures: [{ ...openVsx, state: 'no_key' }], origin: null }), 'vsx', [vsx]);
    expect(kind()).toContain('Registry signature, key unavailable');
    // One whose signer an anchor knows keeps its badge.
    root = await report(repositoryReport({ state: 'none', signatures: [{ ...openVsx, trust: sigstoreEntry({}).trust }], origin: null }), 'vsx', [vsx]);
    expect(root.querySelector('[data-testid="signature-entry"] [data-testid="signature-badge"]')).not.toBeNull();

    root = await report(repositoryReport({ state: 'none', signatures: [], attestations: [issuedReceiptEntry()], origin: null }), 'go', [goModules]);
    state = text(root.querySelector('[data-testid="signature-state"]')!);
    expect(state).toBe(`${listed} This format has no signatures of the publisher.`);
  });

  it('R-SIG-009 nothing listed on a format without a kind of the publisher: no signature, and the format has none of the publisher', async () => {
    const root = await report(repositoryReport({ state: 'none', signatures: [], origin: null }), 'vsx', [vsx]);
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toBe('No signature. No signature found. This format has no signatures of the publisher.');
  });

  it("R-SIG-009 a format with kinds of the publisher names them after the registry's signature, never 'no signature'", async () => {
    const root = await report(repositoryReport({ state: 'none', signatures: [npmjs], origin: null }), 'npm', [npm]);
    const state = text(root.querySelector('[data-testid="signature-state"]')!);
    expect(state).toBe(`${listed} Signatures this format knows: provenance attestation.`);
    expect(state).not.toMatch(/No signature\./);
  });

  it('R-SIG-030 a Debian package says that apt checks the index and lists the releases that cover it', async () => {
    const root = await report(
      repositoryReport({
        state: 'none',
        signatures: [],
        covering: [{ release: 'dists/bookworm/InRelease', suite: 'bookworm', date: '2026-11-20T00:00:00Z', state: 'verified_public', signatures: [] }],
      }),
      'deb',
    );
    expect(text(root.querySelector('[data-testid="signature-state"]')!)).toContain("apt checks the signature of this repository's index, not of the package.");
    expect(text(root.querySelector('[data-testid="signature-covering"]')!)).toContain('bookworm');
    expect(text(root.querySelector('[data-testid="signature-covering"]')!)).toContain('Verified · public');
  });

  it("R-APK-024 an apk package names its signature and, in a local or virtual repository, that apk checks the repository's index", async () => {
    const signed = sigstoreEntry({ scheme: 'apk-rsa', signer: 'alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub' });
    const sentence = "apk checks the signature of this repository's index, which holds each package's checksum.";
    let root = await report(repositoryReport({ repository: 'os/alpine-local', state: 'verified_public', signatures: [signed] }), 'apk');
    expect(text(root.querySelector('[data-testid="signature-apk"]')!)).toBe(sentence);
    expect(text(root)).toContain('apk package signature');
    root = await report(repositoryReport({ repository: 'os/alpine-remote', class: 'remote', state: 'untrusted', untrustedReason: 'signer_unknown', signatures: [signed] }), 'apk');
    expect(root.querySelector('[data-testid="signature-apk"]')).toBeNull();
  });

  it("R-GEMS-027 a signed gem names its signature in RubyGems' words", async () => {
    const signed = sigstoreEntry({ scheme: 'gem-x509', signer: 'CN=dev' });
    const root = await report(repositoryReport({ repository: 'ruby/gems-local', state: 'verified_internal', signatures: [signed] }), 'rubygems');
    expect(text(root)).toContain('gem signature');
  });

  it("R-TF-016 a Terraform remote's provider lists the upstream's signed SHA256SUMS that names it", async () => {
    const sums = 'terraform-provider-inventory_0.3.0_SHA256SUMS';
    const root = await report(
      repositoryReport({
        state: 'none',
        signatures: [],
        covering: [{ release: 'mirror/registry.upstream.test/acme/inventory/0.3.0/' + sums, suite: sums, state: 'not_checked', signatures: [] }],
      }),
      'terraform',
    );
    expect([...root.querySelectorAll('.sig-heading')].map(text)).toContain('Checksum files signed by the upstream that name this provider');
    expect(text(root.querySelector('[data-testid="signature-covering"]')!)).toContain(sums);
    expect(root.querySelector('[data-testid="signature-deb"]')).toBeNull();
  });

  it('R-SIG-024 an image lists its attestations and SBOMs apart, in a table', async () => {
    const sbom = sigstoreEntry({ id: 12, role: 'attestation', type: 'https://spdx.dev/Document', platform: 'linux/amd64', size: 18200 });
    const root = await report(repositoryReport({ attestations: [sbom] }));
    const table = root.querySelector('.sig-attestations table')!;
    expect(text(table)).toContain('https://spdx.dev/Document');
    expect(text(table)).toContain('linux/amd64');
    expect(root.querySelectorAll('[data-testid="signature-entry"]')).toHaveLength(1);
  });
});

describe('The words of the signatures (R-SIG-009, R-SIG-010, R-SIG-035)', () => {
  it('R-SIG-009 only the four states carry a badge', () => {
    expect(signatureBadge('verified_public', null)?.tone).toBe('ok');
    expect(signatureBadge('untrusted', 'signer_blocked')?.tone).toBe('neutral');
    expect(signatureBadge('invalid', null)?.tone).toBe('bad');
    expect(signatureBadge('none', null)).toBeNull();
  });

  it('R-SIG-008 a signature\'s own verdict follows its integrity state and its trust', () => {
    const e = (over: Partial<SignatureEntry>): SignatureEntry => sigstoreEntry(over);
    expect(entryBadgeState(e({}))).toBe('verified_internal');
    expect(entryBadgeState(e({ state: 'no_key', trust: null }))).toBe('untrusted');
    expect(entryBadgeState(e({ state: 'invalid', trust: null }))).toBe('invalid');
    expect(entryBadgeState(e({ state: 'pending', trust: null }))).toBeNull();
    expect(entryBadgeState(issuedNpmEntry())).toBeNull();
    expect(schemeWords(e({}))).toBe('Sigstore, keyless');
    expect(schemeWords(e({ identity: undefined, oidcIssuer: undefined }))).toBe('Sigstore, with a key');
  });

  it('R-SIG-007 a certificate that expired since is information', () => {
    const date = (iso: string) => iso.slice(0, 10);
    const now = Date.parse('2026-11-21T12:00:00Z');
    expect(certificateWords({ certificateNotBefore: '2025-01-01T00:00:00Z', certificateNotAfter: '2026-04-30T00:00:00Z' }, now, date)).toBe('expired on 2026-04-30');
    expect(certificateWords({ certificateNotBefore: '2025-01-01T00:00:00Z', certificateNotAfter: '2028-01-01T00:00:00Z' }, now, date)).toBe('valid until 2028-01-01');
  });

  const origin = (over: Partial<SignatureOrigin>): SignatureOrigin => ({ kind: 'uploaded', principalKind: null, principalName: null, ci: null, upstreamUrl: null, ...over });

  it('R-SIG-010 the origin of a pipeline names its repository, ref and run', () => {
    expect(originParts(origin({ principalKind: 'ci', principalName: 'ci:portal', ci: { repositoryPath: 'platform/portal', ref: 'main', runId: '88231' } }))).toEqual([
      'Uploaded by CI job platform/portal',
      'main',
      'run 88231',
    ]);
    expect(originParts(origin({ principalKind: 'ci', ci: {} }))).toEqual(['Uploaded by a CI job']);
    expect(originParts(origin({ kind: 'fetched', upstreamUrl: 'https://registry.npmjs.org/', at: '2026-11-21T08:00:00Z' }))).toEqual(['Fetched from https://registry.npmjs.org/']);
    expect(knownKindsSentence([])).toBe('This format has no signatures of the publisher.');
  });

  it('R-SIG-010 R-SIG-051 an origin that names nobody says the kind of account a receipt states, and "Uploaded" where none is told', () => {
    const words = (['user', 'service_account', 'ci', 'anonymous', null] as const).map((principalKind) => originParts(origin({ principalKind })).join('|'));
    expect(words).toEqual(['Uploaded by a user', 'Uploaded by a service account', 'Uploaded by a CI job', 'Uploaded without signing in', 'Uploaded']);
    expect(originParts(origin({ principalKind: 'user', principalName: 'priya' }))).toEqual(['Uploaded by priya']);
  });

  it('R-SIG-009 the German sentence of a PyPI file names its kinds in German, none in English', () => {
    const kinds = ['publish attestation', 'provenance attestation'];
    expect(knownKindsSentence(kinds)).toBe('Signatures this format knows: publish attestation, provenance attestation.');
    const unit = /<unit id="(sig\.kinds\.[^"]+|sig\.kind-name\.[^"]+)">[\s\S]*?<target>([\s\S]*?)<\/target>/g;
    const ph = (t: string): string => t.replace(/<ph id="\d+" equiv="([^"]+)"[^>]*\/>/g, '{$$$1}');
    loadTranslations(Object.fromEntries([...german.matchAll(unit)].map((m) => [m[1]!, ph(m[2]!)])));
    try {
      const sentence = knownKindsSentence(kinds);
      expect(sentence).toBe('Signaturen, die dieses Format kennt: Veröffentlichungs-Attestierung, Provenienz-Attestierung.');
      for (const k of kinds) expect(sentence).not.toContain(k);
      // Q-SIG-530: a format without a kind of the publisher, in German too, denies none of a registry's signature listed below.
      expect(knownKindsSentence([])).toBe('Dieses Format hat keine Signaturen des Herausgebers.');
    } finally {
      clearTranslations();
    }
  });

  it('R-SIG-024 an attestation without a predicate or media type is named by its scheme in words, not by its identifier', () => {
    const att = (over: Partial<SignatureEntry>): SignatureEntry => sigstoreEntry({ role: 'attestation', ...over });
    expect(attestationType(att({ type: 'https://spdx.dev/Document' }))).toBe('https://spdx.dev/Document');
    expect(attestationType(att({ type: 'sigstore-bundle', scheme: 'sigstore-bundle' }))).toBe('Sigstore, keyless');
    expect(entryKind(att({ type: 'unknown', scheme: 'unknown', schemeName: undefined }))).toBe('an unknown scheme');
  });
});
