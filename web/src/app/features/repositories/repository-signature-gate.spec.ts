import { ApiError } from '../../api/problem';
import { PackagesApi } from '../../api/packages-api';
import { RepositorySignatureSettings, SignaturesApi } from '../../api/signatures-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { FakeSignaturesApi, gatePreview, signatureAnchor, signatureBlock, signatureRefusal, signatureRelease } from '../../api/testing/fakes-signatures';
import { SessionStore } from '../../core/session-store';
import { browserStorage, button, buttonByText, expectAccessible, helpSigns, inProject, openSection, renderScreen, settle, text } from '../../testing/screen';
import { PackageVersionPage } from '../packages/package-version';
import { SignatureRefusals } from '../vulnerabilities/signature-refusals';
import { SignatureReleases } from '../vulnerabilities/signature-releases';
import { RepositorySignaturesSection } from './repository-signatures';
import { gateOrder } from './signature-gate-order';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
/** The words of an element without the glyph names of its icons. */
const words = (el: Element): string => {
  const copy = el.cloneNode(true) as Element;
  copy.querySelectorAll('.material-icons').forEach((i) => i.remove());
  return text(copy);
};
/** A row's cells, each by its words. */
const cells = (tr: Element): string[] => [...tr.children].map((c) => words(c));
const ADMIN = ['repositories:read-config', 'repositories:write-config', 'settings:read', 'content:metadata-read', 'vulnerabilities:triage'];
/** A project Owner holds no capability: the Owner role of `authz/me` alone, which the section receives as canChange without canWeaken. */
const OWNER: readonly string[] = [];

/** The anchors of the project `web`'s scope: the private CA and the release key of the installation, the team's own key. */
function scope(api: FakeSignaturesApi): void {
  api.current = { ...api.current, projectAnchors: true };
  api.anchorList = [
    signatureAnchor(),
    signatureAnchor({ id: 8, key: 'release-key', title: 'Release key', kind: 'openpgp', fingerprints: [{ kind: 'openpgp', value: 'C0FFEE'.padEnd(40, '0') }] }),
  ];
  api.projectList = { web: [signatureAnchor({ id: 9, scope: 'project', project: 'web', key: 'team-key', title: 'Team web signing key', kind: 'public-key' })] };
}

async function section(
  stored: Partial<RepositorySignatureSettings>,
  over: { format?: string; repoClass?: string; canWeaken?: boolean; capabilities?: readonly string[]; setup?: (api: FakeSignaturesApi) => void } = {},
) {
  const r = await renderScreen(RepositorySignaturesSection, {
    capabilities: over.capabilities ?? ADMIN,
    inputs: {
      repository: 'web/files-internal',
      project: 'web',
      format: over.format ?? 'generic',
      repoClass: over.repoClass ?? 'local',
      stored: { fetch: true, onlyVerified: false, ...stored },
      canChange: true,
      canWeaken: over.canWeaken ?? true,
    },
    setup: (get) => {
      const api = get(SignaturesApi) as FakeSignaturesApi;
      scope(api);
      over.setup?.(api);
    },
  });
  await openSection(r.fixture, r.root, 'Signatures');
  await settle(r.fixture);
  return { ...r, api: r.get(SignaturesApi) as FakeSignaturesApi };
}

const box = (root: HTMLElement): HTMLInputElement =>
  [...root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].find((i) => text(i.labels![0]!).startsWith('Only artifacts'))!;

describe('The gate of a repository in its settings (R-SIG-074, R-SIG-061)', () => {
  it('R-SIG-074 off by default: the box unchecked with its sentence, no anchors, and the preview of switching it on; passes axe', async () => {
    const { root } = await section({}, { setup: (api) => (api.previewAnswer = gatePreview({ pass: 940, refused: { ...gatePreview().refused, missing: 60 } })) });
    expect(box(root).checked).toBe(false);
    // What the gate does is the box's help (R-UI-267).
    expect(helpSigns(box(root).closest('quader-checkbox')!)).toEqual([
      [
        'About Only artifacts with a verified signature can be downloaded from this repository',
        'Artifacts without a signature that a trust anchor of this repository knows are refused. A signature says who signed an artifact, not that it is safe.',
      ],
    ]);
    expect(root.querySelector('[data-testid="gate-anchors"]')).toBeNull();
    expect(text(root.querySelector('[data-testid="gate-state"]')!)).toBe('Switched on with the stored anchors: 940 of 1,000 artifacts pass. 60 are refused.');
    await expectAccessible(root);
  });

  it('R-SIG-074 on with any anchor: the warning that the public Sigstore counts, and the stored state with its dashboard link', async () => {
    const { root } = await section({ onlyVerified: true, anchors: [] });
    expect(box(root).checked).toBe(true);
    expect(words(root.querySelector('[data-testid="gate-any-warning"]')!)).toBe(
      'This includes the public Sigstore, where anyone can sign. Choose anchors to accept only your own signers.',
    );
    expect(text(root.querySelector('[data-testid="gate-state"]')!)).toContain('1,000 of 1,000 artifacts pass. 0 are refused. Refused downloads');
  });

  it('R-SIG-072 the preview says under its state line that it counts only what the caller reads, empty or not', async () => {
    const empty = gatePreview({ examined: 0, artifacts: 0, pass: 0 });
    for (const answer of [gatePreview(), empty]) {
      const { root } = await section({ onlyVerified: true }, { setup: (api) => (api.previewAnswer = answer) });
      const scopeLine = root.querySelector('[data-testid="gate-state"] + [data-testid="gate-scope"]');
      expect(scopeLine && text(scopeLine)).toBe('It counts only the artifacts you may read.');
    }
  });

  it('R-SIG-074 under the gate a remote whose signatures are fetched on their own says what the fetch switched off refuses', async () => {
    const line = async (format: string, stored: Partial<RepositorySignatureSettings>): Promise<string | null> => {
      const { root } = await section({ onlyVerified: true, fetch: false, ...stored }, { format, repoClass: 'remote' });
      const note = root.querySelector('[data-testid="gate-fetch-off"]');
      return note && words(note);
    };
    const general = "The upstream's signatures are not fetched: an artifact whose signature no client downloaded is refused.";
    for (const format of ['generic', 'npm', 'pypi']) expect(await line(format, {}), format).toBe(general);
    expect(await line('oci', {})).toBe('Signatures of images are not fetched: an image whose signature no client pulled is refused.');
    expect(await line('generic', { fetch: true })).toBeNull();
    expect(await line('generic', { onlyVerified: false })).toBeNull();
    expect(await line('maven', {})).toBeNull();
  });

  it('R-SIG-074 chosen anchors list the scope with kind, source and the owner of the key, never its fingerprint, and a removed reference in red', async () => {
    const { root } = await section({ onlyVerified: true, anchors: ['installation/company-ca', 'installation/gone-key'] });
    const rows = [...root.querySelectorAll('[data-testid="gate-anchor-list"] li')].map((li) =>
      [...li.querySelectorAll('.choice-text > span')].map((x) => text(x)).join(' '),
    );
    expect(rows).toEqual([
      'Company code signing CA CA certificate · Added by an administrator · Example Code Signing CA',
      'Release key OpenPGP key · Added by an administrator',
      "Team web signing key Public key · Added by the project's Owner · Example Code Signing CA",
      'Trust anchor not in use (removed, switched off or a timestamping authority) installation/gone-key',
    ]);
    const ticked = [...root.querySelectorAll<HTMLInputElement>('[data-testid="gate-anchor-list"] input')].map((i) => i.checked);
    expect(ticked).toEqual([true, false, false, true]);
    expect(root.querySelector('[data-testid="gate-any-warning"]')).toBeNull();
  });

  it('R-SIG-061 a timestamping authority is no choice, and a stored reference to one is not in use', async () => {
    const { root } = await section(
      { onlyVerified: true, anchors: ['installation/company-ca', 'installation/timestamps'] },
      {
        setup: (api) => {
          api.anchorList = [signatureAnchor(), signatureAnchor({ id: 11, key: 'timestamps', title: 'Timestamps of Example', ca: { certificates: '…', use: 'timestamping' } })];
          api.projectList = { web: [signatureAnchor({ id: 12, scope: 'project', project: 'web', key: 'team-timestamps', title: 'Team timestamps', ca: { certificates: '…', use: 'timestamping' } })] };
        },
      },
    );
    const rows = [...root.querySelectorAll('[data-testid="gate-anchor-list"] li')].map((li) => [...li.querySelectorAll('.choice-text > span')].map((x) => text(x)).join(' '));
    expect(rows).toEqual([
      'Company code signing CA CA certificate · Added by an administrator · Example Code Signing CA',
      'Trust anchor not in use (removed, switched off or a timestamping authority) installation/timestamps',
    ]);
  });

  it('R-SIG-061 an Owner sees a gate that is on read-only, may narrow it by a reference and may not add one', async () => {
    const { fixture, root } = await section(
      { onlyVerified: true, anchors: ['installation/company-ca', 'installation/release-key'] },
      { canWeaken: false, capabilities: OWNER },
    );
    expect(box(root).disabled).toBe(true);
    expect(text(root.querySelector('[data-testid="gate-locked"]')!)).toBe('Only an administrator or someone who triages security findings can loosen this.');
    const any = root.querySelector<HTMLInputElement>('input[type="radio"]')!;
    expect(any.disabled).toBe(true);
    const ticks = [...root.querySelectorAll<HTMLInputElement>('[data-testid="gate-anchor-list"] input')];
    expect(ticks.map((i) => i.disabled)).toEqual([false, false, true]);
    ticks[0]!.click();
    await settle(fixture);
    // One reference stays: the last one cannot be taken away, which would mean any anchor.
    expect(ticks[1]!.disabled).toBe(true);
  });

  it('R-SIG-074 R-SIG-063 a Debian repository says why it offers nothing; checks switched off say that the setting does not apply', async () => {
    const deb = await section({}, { format: 'deb' });
    expect(text(deb.root.querySelector('[data-testid="gate-deb"]')!)).toBe(
      "apt checks the signature of this repository's index, not of a package. This setting is not available for Debian repositories.",
    );
    expect(deb.root.querySelector('input')).toBeNull();
    const off = await section({ onlyVerified: true }, { setup: (api) => (api.previewAnswer = new ApiError(409, { code: 'signatures_not_enabled', requestId: 'r' }, 'r')) });
    expect(words(off.root.querySelector('[data-testid="gate-checks-off"]')!)).toBe('Signature checks are switched off in this installation. This setting does not apply.');
  });

  it('R-SIG-074 switching on asks first with the preview\'s numbers per reason and its examples, then saves the members', async () => {
    const { fixture, root, api } = await section({}, {
      setup: (fake) =>
        (fake.previewAnswer = gatePreview({
          artifacts: 4812,
          pass: 3410,
          pending: 12,
          refused: { missing: 1180, untrusted: 0, notChosen: 0, invalid: 3, blocked: 207, notChecked: 0 },
          examples: [{ repository: 'web/files-internal', path: 'tools/cli-1.2.0.tar.gz', package: null, version: null, reason: 'missing' }],
        })),
    });
    const saved = vi.spyOn(fixture.componentInstance.save, 'emit');
    box(root).click();
    await settle(fixture);
    button(root, /^\s*Save changes/).click();
    await settle(fixture);
    const dialog = text(overlay());
    expect(dialog).toContain(
      '1,390 of 4,812 artifacts in this repository have no verified signature that this setting accepts and will be refused. 12 are still being checked.',
    );
    expect(dialog).toContain("1,180 · No publisher's signature");
    expect(dialog).toContain('207 · Signer blocked');
    expect(dialog).toContain("tools/cli-1.2.0.tar.gz · No publisher's signature");
    expect(api.calls.at(-1)).toEqual({ op: 'preview', body: { repository: 'web/files-internal', anchors: [] } });
    buttonByText(overlay(), 'Save and refuse them').click();
    await settle(fixture);
    expect(saved).toHaveBeenCalledWith({ onlyVerified: true, anchors: [] });
  });

  it('R-SIG-061 the order: on narrows, off and a swap weaken, a reference taken from a list narrows', () => {
    expect(gateOrder({ on: false, anchors: [] }, { on: true, anchors: [] })).toBe('narrowing');
    expect(gateOrder({ on: true, anchors: ['a'] }, { on: false, anchors: ['a'] })).toBe('weakening');
    expect(gateOrder({ on: true, anchors: ['a', 'b'] }, { on: true, anchors: ['a'] })).toBe('narrowing');
    expect(gateOrder({ on: true, anchors: ['a'] }, { on: true, anchors: ['b'] })).toBe('weakening');
    expect(gateOrder({ on: true, anchors: [] }, { on: true, anchors: ['a'] })).toBe('narrowing');
    expect(gateOrder({ on: false, anchors: ['a'] }, { on: false, anchors: [] })).toBe('none');
  });
});

/** Gives `@team-a/ui 1.4.0`'s tarball the member `signatures` of a gate's decision. */
function gated(pkgs: FakePackagesApi, refused: boolean, reason: 'missing' | 'pending' | 'not_checked'): void {
  pkgs.versionList = pkgs.versionList.map((v) =>
    v.version === '1.4.0'
      ? {
          ...v,
          signatures: { state: 'none', stale: false, refused, refusedReason: reason },
          files: v.files.map((f) => ({ ...f, signatures: { state: 'none', stale: false, refused, refusedReason: reason } })),
        }
      : v,
  );
}

async function version(capabilities: readonly string[], refused: boolean, reason: 'missing' | 'pending' | 'not_checked') {
  return renderScreen(
    PackageVersionPage,
    inProject({ capabilities, inputs: { format: 'npm', name: '@team-a/ui', version: '1.4.0', tab: 'files' }, setup: (get) => gated(get(PackagesApi) as FakePackagesApi, refused, reason) }),
  );
}

describe('A refused artifact at its version and in the dashboard (R-SIG-074)', () => {
  it('R-SIG-074 a refused file has a banner in the words of R-SIG-068, "Refused here" with its reason and no Download', async () => {
    const { root } = await version(['content:metadata-read'], true, 'missing');
    expect(text(root.querySelector('[data-testid="signature-banner"] p')!)).toBe(
      'Downloads are refused in web/npm-local: it serves only artifacts with a verified signature, and @team-a/ui 1.4.0 has no signature of its publisher or its build.',
    );
    expect(words(root.querySelector('[data-testid="signature-refused"]')!.closest('td')!)).toBe("Refused here No publisher's signature");
    expect(root.querySelector('.version-tabs a[download]')).toBeNull();
    // Release for this repository is the holder of the triage right's.
    expect([...root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Release for this repository web/npm-local');
  });

  it('R-SIG-074 the banner of a signature that is not checked names the algorithm Quader does not accept as a cause', async () => {
    const { root } = await version(['content:metadata-read'], true, 'not_checked');
    expect(text(root.querySelector('[data-testid="signature-banner"] p')!)).toBe(
      'Downloads are refused in web/npm-local: it serves only artifacts with a verified signature, and @team-a/ui 1.4.0 has a signature of its publisher or its build that Quader cannot read, does not accept because of its algorithm, or could not check, or that does not cover every file.',
    );
  });

  it('R-SIG-074 a pending file shows nothing more than its state: no banner, and Download stays', async () => {
    const { root } = await version(ADMIN, false, 'pending');
    expect(root.querySelector('[data-testid="signature-banner"]')).toBeNull();
    expect(root.querySelector('.version-tabs a[download]')).not.toBeNull();
  });

  it('R-SIG-070 the holder of the triage right releases from the banner: the dialog names the repository and asks for a reason', async () => {
    const { fixture, root, get } = await version(ADMIN, true, 'missing');
    button(root, 'Release for this repository web/npm-local').click();
    await settle(fixture);
    expect(text(overlay().querySelector('[data-testid="release-refusal"]')!)).toBe(
      'web/npm-local serves only artifacts with a verified signature and refuses @team-a/ui 1.4.0. It has no signature of its publisher or its build.',
    );
    const api = get(SignaturesApi) as FakeSignaturesApi;
    buttonByText(overlay(), 'Release for this repository').click();
    await settle(fixture);
    expect(text(overlay())).toContain('A release needs a reason.');
    expect(api.calls.filter((c) => c.op === 'release')).toEqual([]);
  });

  it('R-SIG-074 the dashboard lists refused downloads with Release for this repository for its holders only, and says when there are none', async () => {
    const auditor = await renderScreen(SignatureRefusals, {
      capabilities: ['content:metadata-read', 'vulnerabilities:triage'],
      setup: (get) => ((get(SignaturesApi) as FakeSignaturesApi).refusalList = [signatureRefusal(), signatureRefusal({ sha256: 'b'.repeat(64), release: { reason: 'Hotfix', releasedBy: 'user:noor', releasedAt: '2026-11-21T09:50:00Z' } })]),
    });
    const rows = [...auditor.root.querySelectorAll('[data-testid="signature-refusals"] tbody tr')].map((tr) => cells(tr));
    expect(rows[0]?.slice(0, 3)).toEqual(['portal/api 1.4.0portal/api/_tags/1.4.0', 'web/docker-local', "No publisher's signature"]);
    expect(rows[0]?.at(-2)).toBe('14');
    expect(rows[0]?.at(-1)).toContain('Release for this repository');
    expect(rows[1]?.[2]).toContain('Released by noor');
    expect(rows[1]?.at(-1)).toContain('Withdraw release');
    const reader = await renderScreen(SignatureRefusals, { capabilities: ['content:metadata-read'] });
    expect(text(reader.root.querySelector('[data-testid="signature-refusals"]')!)).toContain('No refused downloads.');
    expect([...reader.root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Release for this repository');
  });
});

describe('The releases of every repository in the dashboard (R-SIG-074)', () => {
  const image = signatureRelease({
    repository: 'web/docker-local', format: 'oci', path: 'web/app/_tags/2.4.0', package: 'web/app', version: '2.4.0', sha256: 'a'.repeat(64),
    releasedAt: '2026-11-22T08:00:00Z', refusedReason: 'untrusted',
  });
  const file = signatureRelease({ repository: 'ops/files', sha256: 'b'.repeat(64), path: null, releasedBy: 'user:olga' });
  const releases = (api: FakeSignaturesApi): void => {
    api.releaseList = { 'web/docker-local': [image], 'ops/files': [file] };
    api.signedBy = { ['fingerprint:' + 'C0FFEE'.padEnd(40, '0')]: ['a'.repeat(64)] };
    api.blockList = [signatureBlock({ id: 4, kind: 'fingerprint', value: 'C0FFEE'.padEnd(40, '0') })];
  };
  const rowsOf = (root: Element): string[][] => [...root.querySelectorAll('[data-testid="signature-releases"] tbody tr')].map((tr) => cells(tr));

  it('R-SIG-074 the section lists every release the reader reads, newest first, an image by its tag, a file without a stored item as An artifact, each digest behind its button; withdraw asks first', async () => {
    const page = await renderScreen(SignatureReleases, { capabilities: ['content:metadata-read', 'vulnerabilities:triage', 'settings:read'], setup: (get) => releases(get(SignaturesApi) as FakeSignaturesApi) });
    const api = page.get(SignaturesApi) as FakeSignaturesApi;
    // Closed, the section reads nothing.
    expect(api.releaseQueries).toEqual([]);
    buttonByText(page.root, 'Releases').click();
    await settle(page.fixture);
    const rows = rowsOf(page.root);
    expect(rows.map((r) => r.slice(0, 2))).toEqual([
      ['web/app 2.4.0', 'web/docker-local'],
      ['An artifact', 'ops/files'],
    ]);
    // The digests are a detail (R-UI-283): no row shows one, each opens from its name's button.
    expect(text(page.root.querySelector('[data-testid="signature-releases"] tbody')!)).not.toContain('sha256:');
    expect([...page.root.querySelectorAll('[data-testid="signature-releases"] tbody quader-hash-details button')].map((b) => b.getAttribute('aria-label'))).toEqual([
      'Checksums of web/app 2.4.0',
      'Checksums of An artifact',
    ]);
    expect(rows[0]?.[2]).toContain('Refused for: Signer not accepted');
    expect(rows[1]?.[3]).toContain('olga');
    buttonByText(page.root.querySelector('[data-testid="signature-releases"] tbody tr')!, 'Withdraw release').click();
    await settle(page.fixture);
    expect(text(overlay())).toContain('Withdraw the release of web/app 2.4.0?');
    buttonByText(overlay(), 'Withdraw release').click();
    await settle(page.fixture);
    expect(api.calls.at(-1)).toEqual({ op: 'withdraw', body: { repository: 'web/docker-local', sha256: 'a'.repeat(64) } });
    expect(rowsOf(page.root)).toHaveLength(1);
    await expectAccessible(page.root);
  });

  it('R-SIG-070 a reader the names and reasons are withheld from reads what each artifact was refused for under that title, and "someone"', async () => {
    const page = await renderScreen(SignatureReleases, {
      capabilities: ['content:metadata-read'],
      setup: (get) => ((get(SignaturesApi) as FakeSignaturesApi).releaseList = { 'web/docker-local': [{ ...image, reason: null, releasedBy: null }] }),
    });
    buttonByText(page.root, 'Releases').click();
    await settle(page.fixture);
    const heads = [...page.root.querySelectorAll('[data-testid="signature-releases"] thead th')].map((th) => text(th));
    expect(heads).toContain('Refused for');
    expect(heads).not.toContain('Reason of the release');
    const [row] = rowsOf(page.root);
    expect(row?.[2]).toBe('Signer not accepted');
    expect(row?.[3]).toContain('someone');
  });

  it('R-SIG-074 a link with a signer opens the section filtered to that signer, as a chip; a reader without the triage right gets no action', async () => {
    const page = await renderScreen(SignatureReleases, {
      capabilities: ['content:metadata-read', 'settings:read'],
      inputs: { signerKind: 'fingerprint', signer: 'C0FFEE'.padEnd(40, '0') },
      setup: (get) => releases(get(SignaturesApi) as FakeSignaturesApi),
    });
    await settle(page.fixture);
    const api = page.get(SignaturesApi) as FakeSignaturesApi;
    expect(api.releaseQueries.at(-1)).toEqual({ repository: undefined, signerKind: 'fingerprint', signer: 'C0FFEE'.padEnd(40, '0'), signerIssuer: undefined });
    expect(rowsOf(page.root).map((r) => r[1])).toEqual(['web/docker-local']);
    expect(text(page.root)).toContain('Signer');
    expect(text(page.root)).toContain('C0FFEE');
    expect([...page.root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Withdraw release');
  });
});

describe('The gate after a recent sign-in (R-AUTHZ-033, R-UI-042)', () => {
  it('R-UI-042 keeps its unsaved choice under its own key and opens with it again, once', async () => {
    browserStorage.clear('session');
    const drafts = (): string[] => browserStorage.entries('session').map(([k]) => k).filter((k) => k.startsWith('quader.draft:'));
    const stored = { onlyVerified: true, anchors: ['installation/company-ca'] };
    const { root, fixture, get } = await section(stored);
    const ticks = (r: HTMLElement): boolean[] => [...r.querySelectorAll<HTMLInputElement>('[data-testid="gate-anchor-list"] input')].map((i) => i.checked);
    root.querySelectorAll<HTMLInputElement>('[data-testid="gate-anchor-list"] input')[1]!.click();
    await settle(fixture);
    get(SessionStore).markReauthRequired();
    await settle(fixture);
    expect(drafts()).toEqual(['quader.draft:/#signatures']);

    const again = await renderScreen(RepositorySignaturesSection, {
      capabilities: ADMIN,
      inputs: { repository: 'web/files-internal', project: 'web', format: 'generic', repoClass: 'local', stored, canChange: true, canWeaken: true },
      setup: (g) => scope(g(SignaturesApi) as FakeSignaturesApi),
    });
    await settle(again.fixture);
    expect(again.root.querySelector('quader-disclosure button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('true');
    expect(ticks(again.root)).toEqual([true, true, false]);
    expect(again.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.disabled).toBe(false);
    expect(drafts()).toEqual([]);
  });
});
