import { describe, expect, it, vi } from 'vitest';
import { CiAccountsApi } from '../../api/ci-accounts-api';
import { CiApi } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { FakeCiAccountsApi, renewOffer, sampleAccount } from '../../api/testing/fakes-ci-accounts';
import { FakeCiApi, sampleIssuer, sampleMapping } from '../../api/testing/fakes-ci';
import { BrowserNavigation } from '../../core/browser-navigation';
import { DraftStore } from '../../shared/drafts';
import { answerOf, buttonByText, renderScreen, settle, text, type, typeInto, waitUntil } from '../../testing/screen';
import { IssuerCreate, IssuerDetail } from './issuer-detail';
import { MappingEditor } from './mapping-editor';
import { PICK_DEBOUNCE_MS } from './pick-field';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const accounts = (get: Get): FakeCiAccountsApi => get(CiAccountsApi) as FakeCiAccountsApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const fields = (): HTMLElement[] => [...overlay().querySelectorAll<HTMLElement>('quader-ci-pick-field')];
const options = (): string[] => [...document.querySelectorAll('[role="option"] .primary')].map((o) => text(o));

const github = sampleIssuer({
  name: 'gh',
  kind: 'github',
  issuer: 'https://token.actions.githubusercontent.com',
  publicIssuer: true,
  pinClaims: ['repository_id', 'repository_owner_id', 'enterprise_id'],
  browseProvider: 'github',
});
const bitbucket = sampleIssuer({
  name: 'bb',
  kind: 'bitbucket',
  issuer: 'https://api.bitbucket.org/2.0/workspaces/acme/pipelines-config/identity/oidc',
  publicIssuer: true,
  pinClaims: ['repositoryUuid', 'workspaceUuid'],
  unconfirmedProtection: 'branch',
  browseProvider: 'bitbucket',
});

/** Opens a step's list, waits for its page and takes the option of that name. */
async function choose(fixture: Parameters<typeof settle>[0], step: number, name: string): Promise<void> {
  const input = fields()[step]!.querySelector('input') as HTMLInputElement;
  await answerOf(fixture, () => input.dispatchEvent(new Event('focus')));
  // The picker focused its first field when it opened, as a browser does, and that field's list may still be on its way.
  const option = (): HTMLElement | undefined =>
    [...document.querySelectorAll<HTMLElement>('[role="option"]')].find((o) => text(o.querySelector('.primary')!) === name);
  await waitUntil(fixture, () => option() !== undefined, `${name} among ${options().join(', ')}`);
  option()!.click();
  await settle(fixture);
}

describe('The pipeline picker (R-UI-281, R-CI-038)', () => {
  it('R-UI-281 the steps search at the provider, page with Show more, mark protected branches, and the pick fills the condition with its labels', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gh' },
      capabilities: ['ci:read', 'ci:write'],
      setup: (g) => ci(g).issuers.push(github),
    });
    buttonByText(root, 'Pick from GitHub…').click();
    await settle(fixture);
    expect(text(overlay())).toContain('Pick from GitHub');
    expect(text(overlay())).toContain('octo-alice');
    await choose(fixture, 0, 'acme');
    // The repositories come in pages of two; Show more reads the next page of the same text.
    const repo = fields()[1]!.querySelector('input') as HTMLInputElement;
    await answerOf(fixture, () => repo.dispatchEvent(new Event('focus')));
    expect(options()).toEqual(['acme/app', 'acme/infra']);
    buttonByText(document.body, 'Show more').click();
    await settle(fixture);
    expect(options()).toEqual(['acme/app', 'acme/infra', 'acme/web']);
    (document.querySelector('[role="option"]') as HTMLElement).click();
    await settle(fixture);
    // Typing waits for the pause and asks once, on the test's clock: within the pause the keys send nothing.
    const calls = accounts(get).calls.length;
    const branch = fields()[2]!.querySelector('input') as HTMLInputElement;
    await answerOf(
      fixture,
      () => {
        type(branch, 'r');
        type(branch, 're');
      },
      PICK_DEBOUNCE_MS - 1,
    );
    expect(accounts(get).calls.slice(calls)).toEqual([]);
    await answerOf(fixture, () => type(branch, 'rel'), PICK_DEBOUNCE_MS);
    expect(accounts(get).calls.slice(calls)).toEqual(['branches acme/app rel']);
    expect(text(document.querySelector('[role="option"]')!)).toContain('Protected');
    (document.querySelector('[role="option"]') as HTMLElement).click();
    await settle(fixture);
    await choose(fixture, 3, 'production');
    expect(text(overlay())).toContain('Jobs of acme/app on release/1.x in production get this mapping.');
    buttonByText(overlay(), 'Use this pick').click();
    await settle(fixture);
    expect(ci(get).picks[0]).toEqual({
      issuer: 'gh',
      project: null,
      pick: { write: false, repository: { id: '812734', path: 'acme/app' }, branch: 'release/1.x', environment: 'production' },
    });
    expect(text(root)).toContain('repository_id = 812734 (acme/app)');
    expect(text(root)).toContain('ref = refs/heads/release/1.x');
  });

  it('R-UI-281 R-API-011 a longer text is cut to the 100 characters the provider is searched with, and the hint in the list describes the field', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gh' },
      capabilities: ['ci:read', 'ci:write'],
      setup: (g) => ci(g).issuers.push(github),
    });
    buttonByText(root, 'Pick from GitHub…').click();
    await settle(fixture);
    const tenant = fields()[0]!.querySelector('input') as HTMLInputElement;
    await answerOf(fixture, () => type(tenant, 'n'.repeat(101)), PICK_DEBOUNCE_MS);
    expect(tenant.value).toHaveLength(100);
    expect(accounts(get).calls.at(-1)).toMatch(/^tenants .* n{100}$/);
    const described = document.getElementById(tenant.getAttribute('aria-describedby')!)!;
    expect(described.closest('.popup')).not.toBeNull();
    expect(text(described)).toMatch(/^The text was cut to 100\s+characters/);
  });

  it('R-UI-281 a write pick on Bitbucket shows the note of R-CI-032, names its branch and lists the issuer\'s workspace alone', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'bb', mapping: 'bb-publish' },
      capabilities: ['ci:read', 'ci:write'],
      setup: (g) => {
        ci(g).issuers.push(bitbucket);
        ci(g).mappings.push(sampleMapping({ name: 'bb-publish', issuer: 'bb', match: { all: [{ claim: 'repositoryUuid', equals: '{1}' }] } }));
        accounts(g).offerResult = {
          offered: true,
          items: [{ name: 'bitbucket', kind: 'bitbucket', webUrl: 'https://bitbucket.org', connect: 'app', startUrl: '/auth/connect/bitbucket/start?key=of-this-session', revocable: false, revokePage: '' }],
        };
        accounts(g).accounts = [sampleAccount({ provider: 'bitbucket', kind: 'bitbucket', login: 'sam-bb' })];
        accounts(g).tenantList.push({ id: '{ws}', name: 'other', kind: 'workspace', key: 'other' });
      },
    });
    buttonByText(root, 'Pick from Bitbucket…').click();
    await settle(fixture);
    expect(overlay().querySelector('[data-testid="ci-unconfirmed-note"]')).not.toBeNull();
    const tenant = fields()[0]!.querySelector('input') as HTMLInputElement;
    await answerOf(fixture, () => tenant.dispatchEvent(new Event('focus')));
    expect(accounts(get).calls.at(-1)).toBe('tenants 00000000-0000-7000-8000-0000000000a1');
    await choose(fixture, 0, 'acme');
    await choose(fixture, 1, 'acme/app');
    // Without a branch a writing pick cannot be used here.
    expect((buttonByText(overlay(), 'Use this pick') as HTMLButtonElement).disabled).toBe(true);
    await choose(fixture, 2, 'main');
    expect((buttonByText(overlay(), 'Use this pick') as HTMLButtonElement).disabled).toBe(false);
  });

  it('R-UI-281 without access in this sign-in the editor keeps its draft and goes through the connect flow back to the picker', async () => {
    const assign = vi.fn();
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gh' },
      capabilities: ['ci:read', 'ci:write'],
      providers: [{ provide: BrowserNavigation, useValue: { assign, current: () => '/ui/en/admin/ci/gh/mappings/new' } }],
      setup: (g) => {
        ci(g).issuers.push(github);
        accounts(g).accounts = [sampleAccount({ activeUntil: null })];
      },
    });
    typeInto(root, 'Name', 'from-a-bounce');
    await settle(fixture);
    renewOffer(accounts(get)); // the editor is open since before a new sign-in: the press reads the address again (R-AUTH-047)
    buttonByText(root, 'Pick from GitHub…').click();
    await settle(fixture);
    expect(assign).toHaveBeenCalledWith(`/auth/connect/github/start?key=of-the-new-session&return_to=${encodeURIComponent('/ui/en/admin/ci/gh/mappings/new?pick=1')}`);
    expect(get(DraftStore).take<{ name: string }>()?.name).toBe('from-a-bounce');
  });

  it('R-UI-281 an access the provider no longer takes is said in full and offers Connect again', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gh' },
      capabilities: ['ci:read', 'ci:write'],
      setup: (g) => ci(g).issuers.push(github),
    });
    accounts(get).failure = new ApiError(409, { code: 'connect_required', detail: 'The provider github no longer accepts this sign-in\'s access (401).', startUrl: '/auth/connect/github/start?key=of-this-session' } as never, 'req-9');
    // The picker focuses its first field when it opens, as a browser does, and that field reads the provider's list at once.
    buttonByText(root, 'Pick from GitHub…').click();
    await waitUntil(fixture, () => text(overlay()).includes('Connect the account again to go on.'), 'the refusal');
    expect(document.activeElement).toBe(fields()[0]!.querySelector('input'));
    expect(text(overlay())).toContain('req-9');
    expect(overlay().querySelector('[data-testid="picker-reconnect"]')).not.toBeNull();
  });

  it('R-CI-038 an issuer offers only the connections of its own CI system for its picker, the one on its host first', async () => {
    const { root, fixture } = await renderScreen(IssuerCreate, {
      setup: (g) => {
        const connection = (name: string, kind: string, webUrl: string) => ({ ...accounts(g).providerList[0]!, name, kind: kind as 'github', webUrl });
        accounts(g).providerList = [
          connection('github', 'github', 'https://github.com'),
          connection('gitlab-corp', 'gitlab', 'https://gitlab.example.com'),
          connection('codeberg', 'forgejo', 'https://codeberg.org'),
        ];
      },
    });
    const select = (): HTMLSelectElement => root.querySelector('select[name="browseProvider"]') as HTMLSelectElement;
    const offered = (): string[] => [...select().options].map((o) => o.value);
    // GitLab, its own instance: only the GitLab connection, filled in by the host.
    typeInto(root, 'Issuer URL', 'https://gitlab.example.com');
    await settle(fixture);
    expect(offered()).toEqual(['gitlab-corp', '']);
    (root.querySelector('[data-testid="ci-kind-github"]') as HTMLButtonElement).click();
    await settle(fixture);
    expect(offered()).toEqual(['github', '']);
    expect(select().value).toBe('github');
  });

  it('R-UI-035 R-UI-216 a failed read of the provider connections stands above More settings with Retry, which fills the picker; a stored connection stays named', async () => {
    const down = (g: Get): void => {
      accounts(g).failure = new ApiError(502, null, null);
      ci(g).issuers = [{ ...github, browseProvider: 'github' }];
    };
    for (const [screen, options, before, after] of [
      [IssuerCreate, { setup: down }, [''], ['gitlab', '']],
      [IssuerDetail, { setup: down, inputs: { issuer: 'gh', tab: 'settings' } }, ['github', ''], ['github', '']],
    ] as const) {
      const { root, fixture, get } = await renderScreen<unknown>(screen, options);
      accounts(get).providerList = [
        { ...accounts(get).providerList[0]!, name: 'gitlab', kind: 'gitlab', webUrl: 'https://gitlab.com' },
        { ...accounts(get).providerList[0]!, name: 'github', kind: 'github', webUrl: 'https://github.com' },
      ];
      const select = (): HTMLSelectElement => root.querySelector('select[name="browseProvider"]') as HTMLSelectElement;
      const offered = (): string[] => [...select().options].map((o) => o.value);
      const notice = () => root.querySelector<HTMLElement>('[data-testid="ci-connections-failure"]');
      expect(text(notice()!)).toContain('The provider connections could not be read, so the Pipeline picker under More settings cannot offer them.');
      expect(notice()!.closest('quader-disclosure')).toBeNull();
      expect(offered()).toEqual(before);
      expect(select().value).toBe(before[0]);
      await answerOf(fixture, () => buttonByText(notice()!, 'Retry').click());
      expect(notice()).toBeNull();
      expect(offered()).toEqual(after);
      expect(select().value).toBe(after[0]);
    }
  });
});
