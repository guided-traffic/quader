import { Component, input, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { PackageDeliveryDecision, PackageVersion } from '../../api/packages-api';
import { SignatureReads } from '../../api/signature-reads';
import { SignatureVersionReport } from '../../api/signatures-api';
import { repositoryReport } from '../../api/testing/fakes-signatures';
import { provideRouter } from '@angular/router';
import { settle, text } from '../../testing/screen';
import { VSX_BLOCK_ACT } from '../acts';
import { VsxExtensionView } from './vsx-extension';
import { VsxExtension, vsxDependencies, vsxExtension, vsxLinks, vsxNamed } from './vsx-facts';

/** The metadata of a version of `acme.portal-tools`, as view.go of the format answers it: two platforms, one stored and signed. */
const metadata = (): Record<string, unknown> => ({
  kind: 'vsx-extension',
  extension: {
    id: 'acme.portal-tools',
    namespace: 'acme',
    displayName: 'Portal Tools',
    namespaceDisplayName: 'ACME Corp',
    verified: true,
    publishedBy: 'jdoe',
    categories: ['Linters', 7],
    uuid: 'b6a1c2d3-0000-4000-8000-000000000001',
    homepage: 'https://acme.example/portal-tools',
    repository: 'javascript:alert(1)',
    bugs: '',
  },
  version: { engine: '^1.80.0', preRelease: false },
  platforms: [
    { platform: 'linux-x64', published: '2026-12-01T10:00:00Z', signatureListed: true, stored: true, signature: 'verified', keyId: 'k-1' },
    { platform: 'win32-x64', published: '2026-12-01T10:00:00Z', signatureListed: true, stored: false, signature: '' },
    { published: '2026-12-01T10:00:00Z' },
  ],
  pack: ['acme.portal-snippets', 'badpub.tracker'],
  dependencies: ['redhat.vscode-yaml', 'acme.portal-snippets'],
});

const decision = (delivered: boolean, reason?: 'blocked' | 'notAllowed'): PackageDeliveryDecision =>
  ({
    delivered,
    ...(reason ? { reason } : {}),
    decidedBy: reason === 'blocked' ? { kind: 'section', subject: 'badpub.*', effect: 'block' } : { mode: delivered ? 'allExceptBlocked' : 'onlyAllowed' },
  }) as PackageDeliveryDecision;

describe("A VS Code extension's version page (formats/vsx.md R-VSX-025)", () => {
  it('R-VSX-025 reads the extension, its platforms and its addresses, and skips what has the wrong type', () => {
    const x = vsxExtension(metadata())!;
    expect([x.id, x.namespace, x.displayName, x.namespaceDisplayName, x.verified, x.publishedBy, x.engine]).toEqual([
      'acme.portal-tools',
      'acme',
      'Portal Tools',
      'ACME Corp',
      true,
      'jdoe',
      '^1.80.0',
    ]);
    expect(x.categories).toEqual(['Linters']);
    expect(x.platforms.map((p) => [p.platform, p.stored, p.signature, p.keyId])).toEqual([
      ['linux-x64', true, 'verified', 'k-1'],
      ['win32-x64', false, '', ''],
    ]);
    // A javascript: address is no link; an empty one is no row.
    expect(vsxLinks(metadata()).map((l) => [l.label, l.href])).toEqual([
      ['Homepage', 'https://acme.example/portal-tools'],
      ['Source repository', null],
    ]);
    expect(vsxExtension({ name: 'left-pad' })).toBeNull();
  });

  it("R-VSX-025 R-CUR-018 the pack and the dependencies stand by the manifest's words, each with the tab Upstream's mark of the remote's decision once it is read", () => {
    expect(vsxNamed(metadata())).toEqual(['acme.portal-snippets', 'badpub.tracker', 'redhat.vscode-yaml']);
    const decisions = new Map([
      ['acme.portal-snippets', decision(true)],
      ['badpub.tracker', decision(false, 'blocked')],
      ['redhat.vscode-yaml', decision(false, 'notAllowed')],
    ]);
    const groups = vsxDependencies(metadata(), decisions);
    const marks = (gs: typeof groups) => gs.map((g) => [g.label, g.entries.map((e) => [e.alternatives[0]!.name, e.status && `${e.status.look} ${e.status.icon} ${e.status.text}`])]);
    // Blocked in the warning tone with its icon, as the tab Upstream marks a block of every format; the rest neutral (Q-UI-2581).
    expect(marks(groups)).toEqual([
      ['extensionPack', [['acme.portal-snippets', 'badge check Delivered'], ['badpub.tracker', 'warn block Blocked']]],
      ['extensionDependencies', [['redhat.vscode-yaml', 'badge remove_circle_outline Not allowed'], ['acme.portal-snippets', 'badge check Delivered']]],
    ]);
    expect(groups.flatMap((g) => g.entries.map((e) => e.mark))).toEqual([null, null, null, null]);
    // Before the decisions are read, or without a remote to ask, the entries stand without a mark.
    expect(vsxDependencies(metadata(), new Map()).flatMap((g) => g.entries.map((e) => e.status ?? null))).toEqual([null, null, null, null]);
    expect(vsxDependencies({ ...metadata(), pack: [], dependencies: [] }, new Map())).toEqual([]);
  });

  @Component({ selector: 'quader-test-block', template: `<span data-testid="block-act">{{ repository() }} {{ id() }} {{ namespace() }}</span>` })
  class BlockStub {
    readonly repository = input('');
    readonly id = input('');
    readonly namespace = input('');
    readonly changed = input<() => void>(() => undefined);
  }

  @Component({ imports: [VsxExtensionView], template: `<quader-vsx-extension [extension]="x()" [version]="v" />` })
  class Host {
    readonly x = signal<VsxExtension>(vsxExtension(metadata())!);
    v = { repositories: [{ key: 'platform/vsx-remote', class: 'remote' }] } as unknown as PackageVersion;
  }

  /** The block's surroundings: the act, a router for its links, and the signature report of the version. */
  const providers = (repositories: SignatureVersionReport['repositories'] = []) => [
    provideRouter([]),
    { provide: VSX_BLOCK_ACT, useValue: { component: BlockStub, offered: signal(true) } },
    { provide: SignatureReads, useValue: { version: async (packageId: string, version: string) => ({ packageId, version, repositories }) } },
  ];

  it("R-VSX-025 R-VSX-015 a stored file reads the registry's signature, never No signature, and the key ID is a detail; the blocks are the act's", async () => {
    TestBed.configureTestingModule({ providers: providers() });
    const fixture = TestBed.createComponent(Host);
    await settle(fixture);
    const el = fixture.nativeElement as HTMLElement;
    const rows = [...el.querySelectorAll('[data-testid="vsx-platforms"] tbody tr')].map((r) => [
      r.querySelector('th')?.textContent?.trim(),
      r.querySelector('td:last-child')?.textContent?.replace('verified', '').trim(),
    ]);
    expect(rows).toEqual([
      ['linux-x64', 'Registry signature verified'],
      ['win32-x64', 'Not stored yet'],
    ]);
    expect(el.textContent).not.toContain('No signature');
    expect(el.querySelector('[data-testid="vsx-verified"]')?.textContent?.trim()).toContain('Verified by the upstream');
    // The key ID stands in the details, not in the table (R-UI-283).
    expect(el.querySelector('[data-testid="vsx-platforms"]')?.textContent).not.toContain('k-1');
    expect(el.querySelector('.vsx-details')?.textContent).toContain('k-1');
    expect(el.querySelector('[data-testid="block-act"]')?.textContent).toBe('platform/vsx-remote acme.portal-tools acme');

    // A version no remote holds has nobody's rules to change.
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: providers() });
    const local = TestBed.createComponent(Host);
    (local.componentInstance as { v: unknown }).v = { repositories: [{ key: 'platform/vsx-local', class: 'local' }] };
    await settle(local);
    expect((local.nativeElement as HTMLElement).querySelector('[data-testid="block-act"]')).toBeNull();
  });

  it('R-VSX-034 a local version says No signature and who uploaded it; a virtual names the member the caller may read, and none it may not', async () => {
    const own = { ...metadata(), platforms: [{ platform: 'universal', published: '2026-12-01T10:00:00Z', stored: true, signature: 'not_signed' }] };
    const show = async (repositories: SignatureVersionReport['repositories']) => {
      TestBed.resetTestingModule();
      TestBed.configureTestingModule({ providers: providers(repositories) });
      const fixture = TestBed.createComponent(Host);
      fixture.componentInstance.x.set(vsxExtension(own)!);
      fixture.componentInstance.v = { packageId: 'p1', version: '1.2.0', repositories: repositories.map((r) => ({ key: r.repository, class: r.class })) } as unknown as PackageVersion;
      await settle(fixture);
      const el = fixture.nativeElement as HTMLElement;
      return { el, all: (id: string) => [...el.querySelectorAll(`[data-testid="${id}"]`)].map((e) => text(e)) };
    };
    const local = repositoryReport({ repository: 'web/vsx-own', signatures: [] });
    const virtual = repositoryReport({ repository: 'web/vsx-all', class: 'virtual', origin: null, members: ['web/vsx-own'], signatures: [] });
    const both = await show([local, virtual]);
    expect(text(both.el.querySelector('[data-testid="vsx-platforms"] tbody td:last-child')!)).toContain('No signature');
    expect(both.all('vsx-origin')).toEqual(['Uploaded by priya']);
    expect(both.all('vsx-member')).toEqual(['web/vsx-own of web/vsx-all']);
    expect(both.el.querySelector('[data-testid="vsx-member"] a')?.getAttribute('href')).toBe('/projects/web/repositories/vsx-own');

    const hidden = await show([{ ...virtual, members: [] }]);
    expect([hidden.all('vsx-origin'), hidden.all('vsx-member')]).toEqual([[], []]);
  });
});
