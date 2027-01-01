import { onTestFinished } from 'vitest';
import { ApiError } from '../../api/problem';
import { SessionApi } from '../../api/session-api';
import { SignaturesApi } from '../../api/signatures-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeSignaturesApi, signatureAnchor, signatureBlock, signatureRelease, signatureSettings } from '../../api/testing/fakes-signatures';
import { Navigation, areaItems } from '../../core/navigation';
import { SessionStore } from '../../core/session-store';
import { ProjectSignatureAnchors } from '../projects/project-signature-anchors';
import { browserStorage, button, buttonByText, expectAccessible, helpSigns, renderScreen, settle, text, typeInto } from '../../testing/screen';
import { SignatureSettingsPage } from './signature-settings';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const ADMIN = ['settings:read', 'settings:write', 'security-settings:write', 'content:metadata-read'];
const AUDITOR = ['settings:read', 'content:metadata-read'];

const shipped = signatureAnchor({ id: 1, scope: 'shipped', key: 'sigstore-public', title: 'Public Sigstore', kind: 'sigstore', ca: undefined, sigstore: { issuer: '', identityPattern: '.*', trustRoot: 'public' }, createdBy: null });
const helm = signatureAnchor({ id: 2, scope: 'configuration', key: 'gitlab-ci', title: 'GitLab CI signing CA', createdBy: null });
const own = signatureAnchor({ id: 3, scope: 'installation', key: 'release-key', title: 'Release key', kind: 'openpgp', ca: undefined, openpgp: { keys: '…' } });
const authority = signatureAnchor({ id: 4, scope: 'installation', key: 'timestamps', title: 'Timestamps of Example', ca: { certificates: '…', use: 'timestamping' } });

async function render(capabilities: readonly string[], setup?: (api: FakeSignaturesApi) => void) {
  const r = await renderScreen(SignatureSettingsPage, {
    capabilities,
    setup: (get) => {
      const api = get(SignaturesApi) as FakeSignaturesApi;
      api.anchorList = [own, helm, shipped];
      setup?.(api);
    },
  });
  return { ...r, api: r.get(SignaturesApi) as FakeSignaturesApi };
}

const rowOf = (root: ParentNode, title: string): HTMLTableRowElement =>
  [...root.querySelectorAll<HTMLTableRowElement>('tr')].find((tr) => text(tr.querySelector('th') ?? tr).startsWith(title))!;

describe('Admin area › Settings › Signatures (R-SIG-036)', () => {
  it('R-SIG-036 lists the anchors by where they come from: a shipped one with only its switch, a Helm one with both unavailable, an administrator\'s with its switch and Remove; passes axe', async () => {
    const { fixture, root, api } = await render(ADMIN);
    expect(text(root.querySelector('h1')!)).toBe('Signatures');
    expect(text(root.querySelector('[data-testid="signature-promise"]')!)).toContain('It does not tell that the content is safe');
    const titles = [...root.querySelectorAll('section[aria-labelledby="sig-anchors"] tbody th')].map((th) => text(th).split(' ')[0]);
    expect(titles).toEqual(['Public', 'GitLab', 'Release']);
    expect(rowOf(root, 'Public Sigstore').querySelector('quader-switch')).not.toBeNull();
    expect(rowOf(root, 'Public Sigstore').querySelector('td.actions button')).toBeNull();
    // R-UI-270: the Helm configuration's anchor keeps its switch and Remove, greyed out, the key that sets it their reason; neither acts.
    const helmRow = rowOf(root, 'GitLab CI signing CA');
    expect(text(helmRow)).toContain('From the Helm configuration');
    const sw = helmRow.querySelector<HTMLButtonElement>('quader-switch button[role="switch"]')!;
    const remove = helmRow.querySelector<HTMLButtonElement>('td.actions button')!;
    const reason = (el: Element): string | undefined => document.getElementById(el.getAttribute('aria-describedby') ?? '')?.textContent ?? undefined;
    expect(sw.getAttribute('aria-disabled')).toBe('true');
    expect(reason(sw)).toBe('Set in signatures.anchors of the Helm configuration: change it there.');
    expect(remove.getAttribute('aria-disabled')).toBe('true');
    expect(reason(remove)).toBe('Declared in signatures.anchors of the Helm configuration: remove it there.');
    sw.click();
    remove.click();
    await settle(fixture);
    expect(api.calls).toEqual([]);
    expect(rowOf(root, 'Release key').querySelector('quader-switch')).not.toBeNull();
    expect(text(rowOf(root, 'Release key').querySelector('td.actions')!)).toContain('Remove');
    await expectAccessible(root);
  });

  it('R-UI-300 the help of the column Signatures says where they are counted: the installation for its anchors, its project for a project\'s', async () => {
    const team = signatureAnchor({ id: 9, scope: 'project', project: 'web', title: 'Team key', signatures: 4 });
    const { root } = await render(ADMIN, (api) => (api.projectList = { web: [team] }));
    const [installation, projects] = [...root.querySelectorAll('quader-anchor-table')];
    expect(helpSigns(installation!)).toEqual([['About the column Signatures', "The signatures this anchor knows, or whose time it proved, in the installation's scope."]]);
    expect(text(projects!)).toContain('Team key');
    expect(helpSigns(projects!)).toEqual([['About the column Signatures', 'The signatures this anchor knows, or whose time it proved, in its project.']]);
  });

  it('R-SIG-036 the switch is a check box for the security settings\' writer and text for an auditor, who is offered no action', async () => {
    const admin = await render(ADMIN);
    const section = admin.root.querySelector('section[aria-labelledby="sig-project-anchors"]')!;
    expect(section.querySelector('input[type="checkbox"]')).not.toBeNull();
    // What the switch means is its help (R-UI-267), not a paragraph under it.
    const help: [string, string] = [
      'About Project owners may add trust anchors for their project',
      'Project anchors apply only to the repositories of their project. A project cannot switch off an anchor of the installation.',
    ];
    expect(helpSigns(section.querySelector('form')!)).toEqual([help]);
    expect(section.querySelector('form p.muted:not(:has(quader-time-ago))')).toBeNull();
    const auditor = await render(AUDITOR);
    const state = auditor.root.querySelector('[data-testid="project-anchors-state"]')!;
    expect(text(state.querySelector('.help-anchor')!)).toBe('Project owners may add trust anchors for their project is off.');
    expect(helpSigns(state)).toEqual([help]);
    expect(auditor.root.querySelector('quader-switch')).toBeNull();
    expect([...auditor.root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Add trust anchor');
  });

  it('R-SIG-019 saving the switch sends it with the ETag', async () => {
    const { fixture, root, api } = await render(ADMIN);
    root.querySelector<HTMLInputElement>('section[aria-labelledby="sig-project-anchors"] input[type="checkbox"]')!.click();
    await settle(fixture);
    button(root, /^\s*Save changes/).click();
    await settle(fixture);
    expect(api.calls).toEqual([{ op: 'settings', body: { projectAnchors: true, etag: '"1"' } }]);
  });

  it('R-SIG-017 R-SIG-071 switching a shipped anchor off asks its impact, and with none patches only enabled with its version', async () => {
    const { fixture, root, api } = await render(ADMIN);
    rowOf(root, 'Public Sigstore').querySelector<HTMLButtonElement>('quader-switch button')!.click();
    await settle(fixture);
    expect(api.calls).toEqual([
      { op: 'impact', body: { anchor: 1, change: 'disable' } },
      { op: 'updateAnchor', body: { id: 1, patch: { enabled: false }, version: 1 } },
    ]);
  });

  it('R-SIG-041 R-API-012 a switch refused because the anchor changed reads the list again, so that the mark of a restore is seen', async () => {
    const { fixture, root, api } = await render(ADMIN, (fake) => {
      fake.anchorList = fake.anchorList.map((a) => (a.title === 'Release key' ? { ...a, enabled: false, applied: false } : a));
    });
    expect(rowOf(root, 'Release key').querySelector('[data-testid="anchor-suspended"]')).toBeNull();
    api.anchorList = api.anchorList.map((a) => (a.title === 'Release key' ? { ...a, version: a.version + 1, suspendedAt: '2026-12-31T08:00:00Z' } : a));
    api.failure = new ApiError(412, { code: 'precondition_failed', requestId: 'rid-sig-412' }, 'rid-sig-412');
    rowOf(root, 'Release key').querySelector<HTMLButtonElement>('quader-switch button')!.click();
    await settle(fixture);
    expect(text(rowOf(root, 'Release key').querySelector('[data-testid="anchor-suspended"]')!)).toBe('Switched off by a restore');
    expect(root.textContent).toContain('rid-sig-412');
  });

  it('R-SIG-074 R-SIG-071 removing an anchor that gated repositories rely on asks with the impact and its repositories', async () => {
    const { fixture, root, api } = await render(ADMIN, (fake) => {
      fake.impactAnswer = { artifacts: 132, repositories: 3, complete: true, bound: 'exact', byRepository: [{ repository: 'web/docker-local', artifacts: 120 }, { repository: 'web/npm-local', artifacts: 10 }, { repository: 'ops/files', artifacts: 2 }], released: [], releasedCount: 0 };
    });
    rowOf(root, 'Release key').querySelector<HTMLButtonElement>('td.actions button')!.click();
    await settle(fixture);
    const dialog = text(overlay());
    expect(dialog).toContain('This change makes 132 artifacts in 3 repositories that serve only verified artifacts refused:');
    expect([...overlay().querySelectorAll('ul.items li')].map((li) => text(li))).toEqual(['web/docker-local (120)', 'web/npm-local (10)', 'ops/files (2)']);
    expect(api.calls).toEqual([{ op: 'impact', body: { anchor: 3, change: 'remove' } }]);
  });

  it.each([
    ['removing', 'td.actions button', 'remove', 'Remove the trust anchor Timestamps of Example?'],
    ['switching off', 'quader-switch button', 'disable', 'Switch off the trust anchor Timestamps of Example?'],
  ] as const)('R-SIG-007 R-SIG-071 %s a timestamping authority says what happens to the signatures whose time it proved, not that it knows signers', async (_, control, change, title) => {
    const { fixture, root, api } = await render(ADMIN, (fake) => {
      fake.anchorList = [authority, own];
      fake.impactAnswer = { artifacts: 7, repositories: 1, complete: true, bound: 'upper', byRepository: [{ repository: 'web/npm-local', artifacts: 7 }], released: [], releasedCount: 0 };
    });
    rowOf(root, authority.title).querySelector<HTMLButtonElement>(control)!.click();
    await settle(fixture);
    const dialog = text(overlay());
    expect(dialog).toContain(title);
    expect(dialog).toContain('Signatures whose time only this authority proved are checked again without it.');
    expect(dialog).toContain('at most 7 artifacts');
    expect(dialog).not.toContain('The signatures it knows');
    expect(api.calls).toEqual([{ op: 'impact', body: { anchor: authority.id, change } }]);
  });

  it('R-SIG-020 lists the blocks with their reasons, and lifting one asks first', async () => {
    const { fixture, root, api } = await render(ADMIN, (fake) => {
      fake.blockList = [signatureBlock()];
    });
    expect(text(root)).toContain('The key of the old build server was copied.');
    buttonByText(root, 'Lift block').click();
    await settle(fixture);
    buttonByText(overlay(), 'Lift block').click();
    await settle(fixture);
    expect(api.calls).toEqual([{ op: 'deleteBlock', body: { id: 3 } }]);
  });

  it('R-SIG-020 a block told without its reason and its maker has a line for neither', async () => {
    const { root } = await render(ADMIN, (fake) => {
      fake.blockList = [signatureBlock({ reason: null, createdBy: null })];
    });
    expect(text(root.querySelector('.block-value')!)).not.toBe('');
    expect(root.querySelector('.block-reason')).toBeNull();
    expect(text(root)).not.toContain('null');
  });

  it('R-SIG-017 shows where the public root comes from, its last confirmation and its last failure', async () => {
    const { root } = await render(ADMIN, (fake) => {
      fake.current = signatureSettings({ trustRoot: { source: 'refreshed', refresh: true, fetchedAt: '2026-11-21T04:17:00Z', checkedAt: '2026-12-20T04:17:00Z', tufVersion: 14, heldRootVersion: null, heldNpmKeysVersion: null, lastError: 'tuf: timeout', lastErrorAt: '2026-12-21T04:18:00Z' } });
    });
    const facts = text(root.querySelector('[data-testid="signature-root"]')!);
    expect(facts).toContain('Refreshed from the Sigstore update repository');
    // The last success stands beside the fetch, and its time says what it is in its title (Q-SIG-536).
    const checked = root.querySelector('[data-testid="signature-root-checked"] time')!;
    expect(checked.getAttribute('datetime')).toBe('2026-12-20T04:17:00Z');
    expect(checked.getAttribute('title')).toMatch(/^A refresh last confirmed on .+ that the root in use is current$/);
    // The sentence stands on a line of its own below the state and its time; the task's English text is a technical detail.
    const failure = root.querySelector('[data-testid="signature-root"] dd .root-failure')!;
    expect(failure.textContent).toContain('The last refresh of the public root failed');
    expect(failure.previousElementSibling?.querySelector('quader-time-ago')).not.toBeNull();
    expect(text(root.querySelector('[data-testid="signature-root"] [data-testid="technical-details"]')!)).toBe('tuf: timeout');
  });

  it('R-SIG-017 says which document a restore holds out of use, for which version, and what ends it', async () => {
    const byRefresh = / until a refresh reaches that version or a release of Quader is installed that ships that state\. Quader asks for the refresh every hour\.$/;
    const byRelease = / until a release of Quader is installed that ships that state\. No refresh runs in this installation: config\.signatures\.trust_root\.refresh is false in the Helm configuration\.$/;
    for (const [heldRootVersion, heldNpmKeysVersion, refresh, says] of [
      [173, null, true, /^The public Sigstore root is out of use since a restore: the backup is from before version 173 of the root, by which something was taken from it\. Signatures/],
      [null, 174, true, /^npm's registry keys are out of use since a restore: the backup is from before their version 174, by which something was taken from them\. Signatures/],
      [173, 174, true, /^The public Sigstore root and npm's registry keys are out of use since a restore: the backup is from before their version 174, by which something was taken from them\. Signatures/],
      [173, 174, false, /^The public Sigstore root and npm's registry keys are out of use since a restore: /],
    ] as const) {
      const { root } = await render(ADMIN, (fake) => {
        const base = signatureSettings();
        fake.current = { ...base, trustRoot: { ...base.trustRoot, refresh, heldRootVersion, heldNpmKeysVersion, lastError: 'tuf: timeout', lastErrorAt: '2026-12-21T04:18:00Z' } };
      });
      const banner = text(root.querySelector('[data-testid="signature-root-held"] span:last-child')!);
      expect(banner).toMatch(says);
      expect(banner).toMatch(refresh ? byRefresh : byRelease);
      // A failed refresh says when the next one runs, where one does.
      const failure = text(root.querySelector('[data-testid="signature-root"] dd .root-failure')!);
      expect(failure).toBe(refresh ? 'The last refresh of the public root failed. Quader tries again an hour after the last attempt.' : 'The last refresh of the public root failed.');
      // The closed section says it too.
      expect(text(root)).toContain('Out of use since a restore');
    }
    const { root } = await render(ADMIN);
    expect(root.querySelector('[data-testid="signature-root-held"]')).toBeNull();
    expect(text(root)).not.toContain('Out of use since a restore');
  });

  it('R-SIG-036 the side bar offers the page to the holder of settings:read', async () => {
    const { get } = await render(AUDITOR);
    const routes = areaItems(get(Navigation).areas().find((a) => a.id === 'admin') ?? null).map((i) => i.route);
    expect(routes).toContain('/admin/settings/signatures');
  });
});

describe('Block signer with released artifacts of the signer (R-SIG-071)', () => {
  const TRIAGE = [...ADMIN, 'vulnerabilities:triage'];
  const two = [
    signatureRelease({ repository: 'web/docker-local', format: 'oci', path: 'web/app/_tags/2.4.0', package: 'web/app', version: '2.4.0', sha256: 'a'.repeat(64) }),
    signatureRelease({ repository: 'web/files-internal', sha256: 'b'.repeat(64), releasedBy: 'user:olga' }),
  ];
  const fill = async (page: Awaited<ReturnType<typeof render>>): Promise<HTMLElement> => {
    buttonByText(page.root, 'Block signer').click();
    await settle(page.fixture);
    const dialog = overlay().querySelector<HTMLElement>('quader-block-dialog')!;
    typeInto(dialog, 'Value', 'ABCDEF0123456789');
    typeInto(dialog, 'Reason', 'The release key was stolen.');
    await settle(page.fixture);
    button(dialog, 'Block signer').click();
    await settle(page.fixture);
    return dialog;
  };
  const withReleases = (fake: FakeSignaturesApi): void => {
    fake.impactAnswer = { artifacts: 0, repositories: 0, complete: true, bound: 'exact', byRepository: [], released: two, releasedCount: 2 };
  };

  it('R-SIG-071 the dialog lists the released artifacts with their reason, who and when, and offers their withdrawal unchosen; blocking leaves them', async () => {
    const page = await render(TRIAGE, withReleases);
    const dialog = await fill(page);
    const released = dialog.querySelector('[data-testid="block-released"]')!;
    // Where the releases come from, why the block does not refuse them, and how they end, in the words of the screens that do it.
    expect(text(released.querySelector('[data-testid="block-released-origin"]')!)).toBe(
      "Someone released 2 artifacts of this signer by hand with Release for this repository, at a refused download under Security audit › Signatures or on the artifact's page, because the repository did not pass them for their signatures. A release lets an artifact through whatever its signatures say, so the block does not refuse them.",
    );
    const end = released.querySelector('[data-testid="block-released-end"]')!;
    expect(text(end)).toBe('They are served until their release is withdrawn: here with Withdraw these releases, or later with Withdraw release under Security audit › Signatures › Releases.');
    expect(end.querySelector('a')!.getAttribute('href')).toBe('/security/signatures#releases');
    expect(released.querySelector('li a')!.getAttribute('href')).toBe('/security/signatures?repository=web%2Fdocker-local#releases');
    const rows = [...released.querySelectorAll('li')].map((li) => text(li));
    expect(rows[0]).toContain('web/app 2.4.0 web/docker-local');
    expect(rows[0]).toContain('The vendor signs from the next release on');
    expect(rows[1]).toContain('tools/hotfix-2.4.1.tar.gz web/files-internal');
    expect(rows[1]).toContain('by olga');
    expect(dialog.querySelector('[data-testid="block-impact"]')).toBeNull();
    const choice = dialog.querySelector<HTMLInputElement>('[data-testid="block-withdraw"] input')!;
    expect(choice.checked).toBe(false);
    await expectAccessible(released);
    button(dialog, 'Block signer').click();
    await settle(page.fixture);
    expect(page.api.calls.at(-1)).toEqual({ op: 'createBlock', body: { kind: 'fingerprint', value: 'ABCDEF0123456789', reason: 'The release key was stolen.' } });
  });

  it('R-SIG-071 a release whose name and reason are withheld from the reader is listed with its time and no gap for them', async () => {
    const page = await render(TRIAGE, (fake) => {
      withReleases(fake);
      fake.impactAnswer = { ...fake.impactAnswer, released: [{ ...two[0]!, reason: null, releasedBy: null }], releasedCount: 1 };
    });
    const dialog = await fill(page);
    expect(text(dialog.querySelector('[data-testid="block-released"] .released-meta')!)).toMatch(/^by someone \S/);
  });

  it('R-SIG-071 choosing the withdrawal names exactly the listed releases in the block\'s request', async () => {
    const page = await render(TRIAGE, withReleases);
    const dialog = await fill(page);
    dialog.querySelector<HTMLInputElement>('[data-testid="block-withdraw"] input')!.click();
    await settle(page.fixture);
    button(dialog, 'Block signer').click();
    await settle(page.fixture);
    expect(page.api.calls.at(-1)).toEqual({
      op: 'createBlock',
      body: {
        kind: 'fingerprint',
        value: 'ABCDEF0123456789',
        reason: 'The release key was stolen.',
        withdrawReleases: [
          { repository: 'web/docker-local', sha256: 'a'.repeat(64) },
          { repository: 'web/files-internal', sha256: 'b'.repeat(64) },
        ],
      },
    });
  });

  it('R-SIG-071 a long list shows five and links to every release of the signer; without the triage right nothing is offered', async () => {
    const many = Array.from({ length: 7 }, (_, i) => signatureRelease({ sha256: String(i).repeat(64) }));
    const page = await render(ADMIN, (fake) => {
      fake.impactAnswer = { artifacts: 3, repositories: 1, complete: true, bound: 'exact', byRepository: [{ repository: 'web/files-internal', artifacts: 3 }], released: many, releasedCount: 9 };
    });
    const dialog = await fill(page);
    expect(dialog.querySelectorAll('[data-testid="block-released"] li')).toHaveLength(5);
    const link = [...dialog.querySelectorAll<HTMLAnchorElement>('a')].find((a) => text(a) === 'All 7 releases of this signer')!;
    expect(link.getAttribute('href')).toBe('/security/signatures?signerKind=fingerprint&signer=ABCDEF0123456789#releases');
    expect(text(dialog)).toContain('2 more in repositories you cannot read.');
    expect(dialog.querySelector('[data-testid="block-withdraw"]')).toBeNull();
    expect(text(dialog.querySelector('[data-testid="block-released-end"]')!)).toBe(
      'They are served until their release is withdrawn with Withdraw release under Security audit › Signatures › Releases.',
    );
    expect(text(dialog.querySelector('[data-testid="block-impact"]')!)).toContain('This change makes 3 artifacts');
  });

  it('R-SIG-071 without released artifacts the dialog stays as it was: no list and no choice', async () => {
    const page = await render(TRIAGE, (fake) => {
      fake.impactAnswer = { artifacts: 2, repositories: 1, complete: true, bound: 'exact', byRepository: [{ repository: 'web/files-internal', artifacts: 2 }], released: [], releasedCount: 0 };
    });
    const dialog = await fill(page);
    expect(dialog.querySelector('[data-testid="block-impact"]')).not.toBeNull();
    expect(dialog.querySelector('[data-testid="block-released"]')).toBeNull();
    expect(text(button(dialog, 'Block signer and refuse them'))).toBe('Block signer and refuse them');
  });
});

describe('Add trust anchor (R-SIG-015)', () => {
  it('R-SIG-036 the form shows the fields of the kind chosen and the key follows the title', async () => {
    const page = await render(ADMIN);
    const { fixture, api } = page;
    buttonByText(page.root, 'Add trust anchor').click();
    await settle(fixture);
    const root = overlay().querySelector('quader-anchor-dialog')!;
    const labels = (): string[] => [...root.querySelectorAll('label.field-label')].map((l) => text(l));
    expect(labels()).toContain('Certificates (PEM)');
    const kind = root.querySelector<HTMLSelectElement>('select[name="kind"]')!;
    kind.value = 'sigstore';
    kind.dispatchEvent(new Event('change'));
    await settle(fixture);
    expect(labels()).toContain('OIDC issuer');
    expect(labels()).not.toContain('Certificates (PEM)');
    const title = root.querySelector<HTMLInputElement>('input[name="title"]')!;
    title.value = 'Company Sigstore';
    title.dispatchEvent(new Event('input'));
    await settle(fixture);
    expect(root.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('company-sigstore');
    for (const [name, value] of [
      ['issuer', 'https://gitlab.example.com'],
      ['identity', 'https://gitlab.example.com/platform/portal//.gitlab-ci.yml@refs/heads/main'],
    ]) {
      const input = root.querySelector<HTMLInputElement>(`input[name="${name}"]`)!;
      input.value = value!;
      input.dispatchEvent(new Event('input'));
    }
    await settle(fixture);
    button(root, 'Add trust anchor').click();
    await settle(fixture);
    expect(api.calls[0]).toEqual({
      op: 'createAnchor',
      body: {
        key: 'company-sigstore',
        title: 'Company Sigstore',
        kind: 'sigstore',
        enabled: true,
        sigstore: { issuer: 'https://gitlab.example.com', identity: 'https://gitlab.example.com/platform/portal//.gitlab-ci.yml@refs/heads/main', trustRoot: 'public' },
      },
    });
  });
});

describe('An anchor whose write needs a recent sign-in (R-API-007, R-UI-042)', () => {
  const reauth = (): ApiError => new ApiError(401, { code: 'reauthentication_required' }, 'r');
  const drafts = (): string[] => browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:')).map(([, v]) => v);
  const set = (root: Element, selector: string, value: string): void => {
    const field = root.querySelector<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>(selector)!;
    field.value = value;
    field.dispatchEvent(new Event(field instanceof HTMLSelectElement ? 'change' : 'input'));
  };

  it('R-UI-042 the installation\'s dialog keeps its entries and opens with them again, which the signing identity of the same page does not take', async () => {
    browserStorage.clear('session');
    const page = await render(ADMIN);
    buttonByText(page.root, 'Add trust anchor').click();
    await settle(page.fixture);
    const dialog = overlay().querySelector('quader-anchor-dialog')!;
    set(dialog, 'select[name="kind"]', 'openpgp');
    await settle(page.fixture);
    set(dialog, 'input[name="title"]', 'Release key');
    set(dialog, 'textarea[name="keys"]', '-----BEGIN PGP PUBLIC KEY BLOCK-----');
    await settle(page.fixture);
    page.api.failure = reauth();
    button(dialog, 'Add trust anchor').click();
    await settle(page.fixture);
    expect(drafts()).toHaveLength(1);

    await render(ADMIN);
    const again = [...overlay().querySelectorAll('quader-anchor-dialog')].at(-1)!;
    expect(again.querySelector<HTMLSelectElement>('select[name="kind"]')!.value).toBe('openpgp');
    expect(again.querySelector<HTMLInputElement>('input[name="title"]')!.value).toBe('Release key');
    expect(again.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('release-key');
    expect(again.querySelector<HTMLTextAreaElement>('textarea[name="keys"]')!.value).toBe('-----BEGIN PGP PUBLIC KEY BLOCK-----');
    expect(drafts()).toEqual([]);
  });

  it('R-UI-042 R-UI-043 a project\'s dialog does the same, and a private key pasted by mistake is not kept', async () => {
    browserStorage.clear('session');
    const owner = (get: <A>(token: abstract new (...args: never[]) => A) => A): void => {
      (get(SessionApi) as FakeSessionApi).meResult = { capabilities: [], projects: [{ key: 'web', role: 'owner' }] as never };
      (get(SignaturesApi) as FakeSignaturesApi).current = signatureSettings({ projectAnchors: true });
    };
    const page = await renderScreen(ProjectSignatureAnchors, { inputs: { project: 'web' }, setup: owner });
    buttonByText(page.root, 'Add trust anchor').click();
    await settle(page.fixture);
    const dialog = [...overlay().querySelectorAll('quader-anchor-dialog')].at(-1)!;
    set(dialog, 'input[name="title"]', 'Team key');
    set(dialog, 'textarea[name="certificates"]', '-----BEGIN EC PRIVATE KEY-----\nMHcC');
    await settle(page.fixture);
    (page.get(SignaturesApi) as FakeSignaturesApi).failure = reauth();
    button(dialog, 'Add trust anchor').click();
    await settle(page.fixture);
    expect(drafts().join()).toContain('Team key');
    expect(drafts().join()).not.toContain('PRIVATE KEY');

    const restored = await renderScreen(ProjectSignatureAnchors, { inputs: { project: 'web' }, setup: owner });
    const again = [...overlay().querySelectorAll('quader-anchor-dialog')].at(-1)!;
    expect(again.querySelector<HTMLInputElement>('input[name="title"]')!.value).toBe('Team key');
    expect(again.querySelector<HTMLTextAreaElement>('textarea[name="certificates"]')!.value).toBe('');
    expect([...again.querySelectorAll('quader-not-kept')].map((n) => n.getAttribute('data-field'))).toEqual(['certificates']);

    // Neither in a title, nor in the key the title suggests.
    set(again, 'input[name="title"]', '-----BEGIN EC PRIVATE KEY-----MHcC');
    set(again, 'textarea[name="certificates"]', '-----BEGIN CERTIFICATE-----');
    await settle(restored.fixture);
    (restored.get(SignaturesApi) as FakeSignaturesApi).failure = reauth();
    button(again, 'Add trust anchor').click();
    await settle(restored.fixture);
    expect(drafts().join()).toContain('BEGIN CERTIFICATE');
    expect(drafts().join()).not.toMatch(/mhcc/i);
  });

  it('R-UI-042 the switch for project trust anchors stands as it was set, once, its section in view, and nothing is sent by itself', async () => {
    browserStorage.clear('session');
    const box = (root: Element): HTMLInputElement => root.querySelector<HTMLInputElement>('section[aria-labelledby="sig-project-anchors"] input[type="checkbox"]')!;
    const first = await render(ADMIN);
    box(first.root).click();
    await settle(first.fixture);
    first.api.failure = reauth();
    button(first.root, /^\s*Save changes/).click();
    first.get(SessionStore).markReauthRequired();
    await settle(first.fixture);
    expect(browserStorage.entries('session').filter(([k]) => k.startsWith('quader.draft:'))).toEqual([['quader.draft:/#signature-switch', '{"projectAnchors":true}']]);

    const shown: Element[] = [];
    Object.defineProperty(HTMLElement.prototype, 'scrollIntoView', { value(this: Element) { shown.push(this); }, configurable: true });
    onTestFinished(() => { delete (HTMLElement.prototype as Partial<HTMLElement>).scrollIntoView; });
    const again = await render(ADMIN);
    expect(box(again.root).checked).toBe(true);
    expect(button(again.root, /^\s*Save changes/).disabled).toBe(false);
    expect(shown.length).toBeGreaterThan(0);
    expect(shown.every((el) => el.getAttribute('aria-labelledby') === 'sig-project-anchors')).toBe(true);
    expect(again.api.calls).toEqual([]);
    expect(drafts()).toEqual([]);
  });
});

describe('Trust anchors in a project (R-SIG-037)', () => {
  const asMember = (role: 'owner' | 'reader') => (get: <A>(token: abstract new (...args: never[]) => A) => A) => {
    (get(SessionApi) as FakeSessionApi).meResult = { capabilities: [], projects: [{ key: 'web', role }] as never };
  };

  it('R-SIG-037 the section is hidden with the switch off and no anchors', async () => {
    const { root } = await renderScreen(ProjectSignatureAnchors, { inputs: { project: 'web' }, setup: asMember('owner') });
    expect(root.querySelector('[data-testid="project-anchors"]')).toBeNull();
  });

  it('R-SIG-037 with the switch on, an Owner may add; the installation\'s anchors stand read-only below', async () => {
    const { root } = await renderScreen(ProjectSignatureAnchors, {
      inputs: { project: 'web' },
      setup: (get) => {
        asMember('owner')(get);
        const api = get(SignaturesApi) as FakeSignaturesApi;
        api.current = signatureSettings({ projectAnchors: true });
        api.anchorList = [own];
      },
    });
    expect(root.querySelector('[data-testid="project-anchors"]')).not.toBeNull();
    expect([...root.querySelectorAll('button')].map((b) => text(b))).toContain('Add trust anchor');
    expect(text(root)).toContain('Also trusted in this project');
    expect(text(root)).toContain('Release key');
  });

  it('R-SIG-037 the project\'s own anchors carry the column of their signatures, the installation\'s below do not: what the whole installation holds is not told here', async () => {
    const { root } = await renderScreen(ProjectSignatureAnchors, {
      inputs: { project: 'web' },
      setup: (get) => {
        asMember('reader')(get);
        const api = get(SignaturesApi) as FakeSignaturesApi;
        api.current = signatureSettings({ projectAnchors: true });
        api.anchorList = [own];
        api.projectList = { web: [signatureAnchor({ id: 9, scope: 'project', project: 'web', title: 'Team key', signatures: 4 })] };
      },
    });
    const [mine, installation] = [...root.querySelectorAll('quader-anchor-table')];
    const headings = (t: Element) => [...t.querySelectorAll('thead th')].map((th) => text(th));
    expect(headings(mine!).some((h) => h.startsWith('Signatures'))).toBe(true);
    expect(text(mine!.querySelector('td.num')!)).toBe('4');
    // The number counts the anchor's own project (R-UI-300), and its help says so.
    expect(helpSigns(mine!)).toEqual([['About the column Signatures', 'The signatures this anchor knows, or whose time it proved, in its project.']]);
    expect(headings(installation!).some((h) => h.startsWith('Signatures'))).toBe(false);
    expect(installation!.querySelector('td.num')).toBeNull();
    // The heading and the row have the same cells: nothing of the row moved under another heading.
    expect(installation!.querySelectorAll('tbody tr:first-child > *').length).toBe(installation!.querySelectorAll('thead th').length);
  });

  it('R-SIG-007 R-SIG-037 removing an anchor of the project says what it did: an authority proved a time, any other anchor knows signers', async () => {
    for (const [anchor, want] of [
      [{ ...authority, scope: 'project', project: 'web' } as const, 'Signatures whose time only this authority proved are checked again without it.'],
      [signatureAnchor({ id: 9, scope: 'project', project: 'web', title: 'Team key' }), 'The signatures it knows read "Signed · signer not trusted" unless another anchor knows their signer.'],
    ] as const) {
      const { fixture, root } = await renderScreen(ProjectSignatureAnchors, {
        inputs: { project: 'web' },
        setup: (get) => {
          asMember('owner')(get);
          const api = get(SignaturesApi) as FakeSignaturesApi;
          api.current = signatureSettings({ projectAnchors: true });
          api.projectList = { web: [anchor] };
        },
      });
      rowOf(root, anchor.title).querySelector<HTMLButtonElement>('td.actions button')!.click();
      await settle(fixture);
      expect(text(overlay())).toContain(want);
      buttonByText(overlay(), 'Cancel').click();
      await settle(fixture);
    }
  });

  it('R-SIG-037 read-only for a member', async () => {
    const { root } = await renderScreen(ProjectSignatureAnchors, {
      inputs: { project: 'web' },
      setup: (get) => {
        asMember('reader')(get);
        const api = get(SignaturesApi) as FakeSignaturesApi;
        api.current = signatureSettings({ projectAnchors: true });
        api.projectList = { web: [signatureAnchor({ id: 9, scope: 'project', project: 'web', title: 'Team key' })] };
      },
    });
    expect(text(root)).toContain('Team key');
    expect([...root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Add trust anchor');
    expect(root.querySelector('td.actions button')).toBeNull();
  });

  it('R-SIG-019 with the switch off, an Owner sees the anchors the project holds as not applied', async () => {
    const { root } = await renderScreen(ProjectSignatureAnchors, {
      inputs: { project: 'web' },
      setup: (get) => {
        asMember('owner')(get);
        (get(SignaturesApi) as FakeSignaturesApi).projectList = { web: [signatureAnchor({ id: 9, scope: 'project', project: 'web', title: 'Team key', applied: false })] };
      },
    });
    expect(text(root.querySelector('[data-testid="project-anchors-off"]')!)).toBe('warningNot applied: project anchors are switched off by an administrator.');
    expect([...root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Add trust anchor');
  });
});
