import { Item } from '../../api/files-api';
import { ApiError } from '../../api/problem';
import { SignatureFileReport, SignaturesApi } from '../../api/signatures-api';
import { FakeSignaturesApi, fileReport, sigstoreEntry } from '../../api/testing/fakes-signatures';
import { FakeRepositoriesApi, GENERIC_FORMAT } from '../../api/testing/fakes-catalog';
import { FormatDescriptor, RepositoriesApi } from '../../api/repositories-api';
import { button, expectAccessible, helpSigns, openSection, renderScreen, settle, text } from '../../testing/screen';
import { RepositoryFile } from './content/repository-file';
import { RepositorySignaturesSection } from './repository-signatures';

const file = (path: string, over: Partial<Item> = {}): Item => ({
  repository: 'web/files-internal',
  path,
  kind: 'file',
  size: 1024,
  mediaType: 'application/gzip',
  digests: { sha256: 'a'.repeat(64) },
  contentStatus: 'ok',
  downloadUrl: `https://quader.example.net/files/web/files-internal/${path}`,
  contentUrl: `/api/v1/projects/web/repositories/files-internal/content/${path}`,
  created: { at: '2026-11-21T08:00:00Z', by: 'user:priya' },
  modified: { at: '2026-11-21T08:00:00Z', by: 'user:priya' },
  updatedAt: '2026-11-21T08:00:00Z',
  package: null,
  upstreamUrl: null,
  itemUrl: 'https://quader.example.net/api/v1/projects/web/repositories/files-internal/items?path=x',
  ...over,
});

describe('The signatures at a file (R-SIG-035, R-SIG-032)', () => {
  it('R-SIG-035 the facts carry the badge, and the section Signatures reads the details once opened', async () => {
    const { fixture, root, get } = await renderScreen(RepositoryFile, {
      inputs: { item: file('tools/tool.tar.gz', { signatures: { state: 'verified_internal', stale: false } }) },
    });
    expect(text(root.querySelector('[data-testid="signature-fact"]')!)).toContain('Verified · internal');
    const api = get(SignaturesApi) as FakeSignaturesApi;
    api.fileAnswer = fileReport();
    expect(api.calls).toEqual([]);
    await openSection(fixture, root, 'Signatures');
    expect(api.calls).toEqual([{ op: 'file', body: { repository: 'web/files-internal', path: 'tools/tool.tar.gz' } }]);
    expect(root.querySelectorAll('[data-testid="signature-entry"]')).toHaveLength(1);
    await expectAccessible(root);
  });

  it('R-SIG-009 a state without a badge is a word in the facts', async () => {
    const { root } = await renderScreen(RepositoryFile, { inputs: { item: file('tools/other.tar.gz', { signatures: { state: 'not_checked', stale: false } }) } });
    expect(text(root.querySelector('[data-testid="signature-fact"]')!)).toBe('Not checked yet');
    expect(root.querySelector('[data-testid="signature-badge"]')).toBeNull();
  });

  // Q-SIG-530: the defect seen on Open VSX's page; the fact, the closed section's line and the details above the listed signature.
  // Q-UI-2582: the fact reads the details at once and names the registry's signature, whose it is and what its check found.
  it("R-SIG-009 a .vsix with only its registry's signature reads unsigned nowhere above it: the fact names it, the section's line, the details", async () => {
    const vsx: FormatDescriptor = { ...GENERIC_FORMAT, name: 'vsx', signatureKinds: [{ name: 'Open VSX registry signature', role: 'registry' }] };
    const registry = sigstoreEntry({ id: 41, role: 'registry', scheme: 'openvsx-ed25519', trust: null, identity: undefined, oidcIssuer: undefined, ci: undefined });
    const { fixture, root } = await renderScreen(RepositoryFile, {
      inputs: { item: file('redhat/java/1.40.0/redhat.java-1.40.0.vsix', { signatures: { state: 'none', stale: false } }), format: 'vsx' },
      setup: (g) => {
        (g(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [vsx];
        (g(SignaturesApi) as FakeSignaturesApi).fileAnswer = fileReport({ state: 'none', signatures: [registry], origin: null });
      },
    });
    await settle(fixture);
    const fact = root.querySelector('[data-testid="signature-fact"]')!;
    expect(text(fact)).toBe('verifiedRegistry signature verified from Open VSX, not from the publisher');
    expect(fact.querySelector('span.ok .material-icons')).not.toBeNull();
    await openSection(fixture, root, 'Signatures');
    expect(text(root.querySelector('[data-testid="signature-entry"]')!)).toContain('Origin confirmed by registry');
    const above = text(root.querySelector('.file-view')!).split('Origin confirmed by registry')[0]!;
    expect(above).toContain('No signature of the publisher, and where the file came from');
    expect(above).toContain('This format has no signatures of the publisher.');
    expect(above.replaceAll('No signature of the publisher', '')).not.toMatch(/No signature|no signatures\./);
  });

  it("R-SIG-009 a registry's signature without its key says so at the fact; a file whose details list none says that the publisher's is missing", async () => {
    const keyless = sigstoreEntry({ id: 42, role: 'registry', scheme: 'openvsx-ed25519', state: 'no_key', trust: null, identity: undefined, oidcIssuer: undefined, ci: undefined });
    const unsigned = file('acme/tools/1.0.0/acme.tools-1.0.0.vsix', { signatures: { state: 'none', stale: false } });
    const first = await renderScreen(RepositoryFile, {
      inputs: { item: unsigned, format: 'vsx' },
      setup: (g) => {
        (g(SignaturesApi) as FakeSignaturesApi).fileAnswer = fileReport({ state: 'none', signatures: [keyless], origin: null });
      },
    });
    await settle(first.fixture);
    const fact = first.root.querySelector('[data-testid="signature-fact"]')!;
    expect(text(fact)).toBe('key_offRegistry signature, key unavailable from Open VSX, not from the publisher');
    expect(fact.querySelector('span.warn')).not.toBeNull();
    const second = await renderScreen(RepositoryFile, {
      inputs: { item: unsigned, format: 'vsx' },
      setup: (g) => {
        (g(SignaturesApi) as FakeSignaturesApi).fileAnswer = fileReport({ state: 'none', signatures: [], origin: null });
      },
    });
    await settle(second.fixture);
    expect(text(second.root.querySelector('[data-testid="signature-fact"]')!)).toBe('No signature of the publisher');
  });

  it('R-SIG-035 the fact of a signature that is not supported says why once the details are read, and nothing before that it takes back', async () => {
    const weak = sigstoreEntry({ scheme: 'gem-x509', state: 'unsupported', reason: 'weak_algorithm', trust: null, oidcIssuer: undefined, ci: undefined });
    const { fixture, root, get } = await renderScreen(RepositoryFile, {
      inputs: { item: file('gems/tool-1.0.0.gem', { signatures: { state: 'verified_internal', stale: false } }), format: 'rubygems' },
    });
    // The screen is stable first: its details are then asked for and held.
    let answer: (r: SignatureFileReport) => void = () => undefined;
    const read = vi.spyOn(get(SignaturesApi), 'file').mockReturnValue(new Promise((r) => (answer = r)));
    fixture.componentRef.setInput('item', file('gems/tool-1.0.0.gem', { signatures: { state: 'unsupported', stale: false } }));
    fixture.detectChanges();
    const fact = () => text(root.querySelector('[data-testid="signature-fact"]')!);
    expect(root.querySelector('[data-testid="signature-fact"] quader-loading')).not.toBeNull();
    expect(fact()).toContain('Loading the signatures.');
    expect(fact()).not.toContain('Scheme not supported');
    answer(fileReport({ state: 'unsupported', signatures: [weak] }));
    await settle(fixture);
    expect(fact()).toBe('Weak signature algorithm');
    expect(root.querySelector('[data-testid="signature-fact"] quader-loading')).toBeNull();
    expect(read).toHaveBeenCalledTimes(1);
    await expectAccessible(root);
  });

  for (const [details, answer] of [
    ['of a scheme Quader does not read', () => Promise.resolve(fileReport({ state: 'unsupported', signatures: [sigstoreEntry({ scheme: 'unknown', state: 'unsupported', reason: 'scheme_unknown', trust: null })] }))],
    ['that cannot be read', () => Promise.reject(new ApiError(503, null, 'rid-sig-503'))],
  ] as const) {
    it(`R-SIG-035 the fact keeps the state's own word with details ${details}`, async () => {
      const { fixture, root } = await renderScreen(RepositoryFile, {
        inputs: { item: file('tools/other.bin', { signatures: { state: 'unsupported', stale: false } }) },
        setup: (g) => {
          vi.spyOn(g(SignaturesApi), 'file').mockImplementation(answer);
        },
      });
      await settle(fixture);
      expect(text(root.querySelector('[data-testid="signature-fact"]')!)).toBe('Scheme not supported');
    });
  }

  it('R-SIG-032 a generic signature file says whose signature it is, by its longest suffix', async () => {
    const { root } = await renderScreen(RepositoryFile, { inputs: { item: file('tools/tool.tar.gz.jws.sig'), format: 'generic' } });
    const facts = [...root.querySelectorAll('dl.file-facts dt')].map((dt) => `${text(dt)}: ${text(dt.nextElementSibling!)}`);
    expect(facts).toContain('Signature of: tool.tar.gz');
  });
});

describe('The fetch of a remote\'s signatures (R-SIG-040)', () => {
  it('R-SIG-040 a remote\'s detail setting is on by default and saves the change', async () => {
    const { fixture, root } = await renderScreen(RepositorySignaturesSection, {
      inputs: { repository: 'web/docker-hub', project: 'web', format: 'oci', repoClass: 'remote', stored: { fetch: true, onlyVerified: false }, canChange: true },
    });
    const saved = vi.spyOn(fixture.componentInstance.save, 'emit');
    await openSection(fixture, root, 'Signatures');
    const box = [...root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].find((i) => text(i.labels![0]!).startsWith('Fetch'))!;
    expect(box.checked).toBe(true);
    // What the fetch does and when to switch it off is its help (R-UI-267); nothing stands under the box.
    expect(helpSigns(box.closest('quader-checkbox')!)).toEqual([
      [
        "About Fetch the upstream's signatures",
        'Quader asks the upstream in the background for the signatures of what this repository stores, at most 600 requests an hour. Switch it off for an upstream with tight rate limits, such as Docker Hub without an account.',
      ],
    ]);
    expect(root.querySelector('#repo-signatures-note')).toBeNull();
    box.click();
    await settle(fixture);
    button(root, /^\s*Save changes/).click();
    expect(saved).toHaveBeenCalledWith({ fetch: false });
  });
});
