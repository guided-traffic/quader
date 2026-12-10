import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { describe, expect, it, vi } from 'vitest';
import { CiApi, CiIssuance } from '../../api/ci-api';
import { LoginApi } from '../../api/login-api';
import { SessionApi } from '../../api/session-api';
import { FakeLoginApi, FakeSessionApi } from '../../api/testing/fakes';
import { FakeCiApi, sampleIssuance, sampleIssuer, sampleMapping } from '../../api/testing/fakes-ci';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { DIALOG_DATA, DialogRef } from '../../shared/ui/dialog';
import { answerOf, buttonByText, renderScreen, settle, text, type } from '../../testing/screen';
import { ClaimTester } from './claim-tester';
import { derivedNotes, mappingInputOf } from './ci-view-model';
import { IssuanceDetailData, IssuanceDetailDialog } from './issuance-list';
import { IssuancesPage } from './issuances-page';
import { MappingEditor } from './mapping-editor';

/*
 * The screens of the grants that follow the job's subject (R-CI-024, Q-UI-1862 to Q-UI-1864): the mapping editor's disclosure, the
 * provider select, the claim tester's rows, the issuance's detail and mark, and the CI view's note. Component tier against the fakes,
 * one mapping and one record each.
 */

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;

const disclosure = (root: HTMLElement): HTMLElement => root.querySelector('[data-testid="ci-derived"]') as HTMLElement;
const isOpen = (root: HTMLElement): boolean => disclosure(root).querySelector('button[aria-expanded]')!.getAttribute('aria-expanded') === 'true';
const tick = (root: HTMLElement, testid: string): HTMLInputElement =>
  root.querySelector(`[data-testid="${testid}"] input`) as HTMLInputElement;
const select = (root: HTMLElement, name: string): HTMLSelectElement => root.querySelector(`select[name="${name}"]`) as HTMLSelectElement;

/** A system mapping of the fake's GitLab issuer whose grants follow the job's subject in all three ways. */
const derivedMapping = sampleMapping({
  name: 'team-a-derived',
  priority: 200,
  grants: {
    policies: ['ci-read-internal'],
    groups: [],
    inline: [],
    serviceAccounts: ['deploy-bot'],
    groupsFromClaim: { claim: 'groups_direct', template: 'gitlab-com-{{ value | slug }}', allowed: ['gitlab-com-*'] },
    triggeringUser: { loginProvider: 'corp', ifUnknown: 'deny' },
  },
});

/** A caller without any capability that is Owner of `web` (Q-CI-26). */
function projectOwner(get: Get): void {
  (get(SessionApi) as FakeSessionApi).meResult = { roles: [], capabilities: [], principals: ['user:alice'], projects: [{ key: 'web', role: 'owner' }] };
  (get(RepositoriesApi) as FakeRepositoriesApi).repositories.forEach((r) => (r.project = r.key === 'generic-local' ? 'web' : r.project));
}

describe('The grants that follow the job’s subject in the mapping editor (R-CI-024, R-UI-035)', () => {
  it('R-CI-024 a new mapping keeps the plain path: the disclosure is closed and its save sends none of the three', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    expect(isOpen(root)).toBe(false);
    expect(text(disclosure(root))).toContain('Grants that follow the job');
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const name = root.querySelector('input[name="name"]') as HTMLInputElement;
    type(name, 'plain-read');
    type(root.querySelector('textarea[id$="-value"]') as HTMLTextAreaElement, '4711');
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    type(root.querySelector('textarea[name="repositories-0"]') as HTMLTextAreaElement, 'npm-internal');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const stored = ci(get).mappings.find((m) => m.name === 'plain-read')!;
    expect(stored.grants.serviceAccounts).toBeUndefined();
    expect(stored.grants.groupsFromClaim).toBeUndefined();
    expect(stored.grants.triggeringUser).toBeUndefined();
  });

  it('R-CI-024 a stored mapping that holds one opens the disclosure with each member as stored', async () => {
    const { root } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', mapping: 'team-a-derived' },
      setup: (g) => ci(g).mappings.push(derivedMapping),
    });
    expect(isOpen(root)).toBe(true);
    expect(tick(root, 'ci-triggering-user').checked).toBe(true);
    expect(select(root, 'loginProvider').value).toBe('corp');
    expect(select(root, 'ifUnknown').value).toBe('deny');
    expect(text(disclosure(root).querySelector('quader-principal-field')!)).toContain('deploy-bot');
    expect(tick(root, 'ci-claim-groups').checked).toBe(true);
    expect((root.querySelector('input[name="claimGroupsClaim"]') as HTMLInputElement).value).toBe('groups_direct');
    expect((root.querySelector('textarea[name="claimGroupsAllowed"]') as HTMLTextAreaElement).value).toBe('gitlab-com-*');
  });

  it('R-CI-024 a project’s mapping offers only the bound: no service accounts and no groups of a claim', async () => {
    const { root } = await renderScreen(MappingEditor, { inputs: { project: 'web', issuer: 'gitlab-com' }, capabilities: [], setup: projectOwner });
    expect(tick(root, 'ci-triggering-user')).not.toBeNull();
    expect(disclosure(root).querySelector('quader-principal-field')).toBeNull();
    expect(root.querySelector('[data-testid="ci-claim-groups"]')).toBeNull();
    expect(root.querySelector('[data-testid="ci-claim-groups-public"]')).toBeNull();
  });

  it('R-CI-024 on a public issuer the groups of a claim are hidden, and one line says why', async () => {
    const { root } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => (ci(g).issuers = [sampleIssuer({ publicIssuer: true })]),
    });
    expect(root.querySelector('[data-testid="ci-claim-groups"]')).toBeNull();
    expect(text(root.querySelector('[data-testid="ci-claim-groups-public"]')!)).toContain('on a public issuer anyone can create a group');
    expect(disclosure(root).querySelector('quader-principal-field')).not.toBeNull();
  });

  it('R-CI-024 the provider select offers the sign-in’s providers, a tick takes the first, and Refuse is the value of “if no person is found”', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => {
        (g(LoginApi) as FakeLoginApi).optionsResult.providers = [
          { id: 'corp', displayName: 'Corporate SSO', startUrl: '/auth/oidc/corp/start', available: true },
          { id: 'gitlab', displayName: 'GitLab', startUrl: '/auth/oidc/gitlab/start', available: true },
        ];
      },
    });
    tick(root, 'ci-triggering-user').click();
    await settle(fixture);
    expect([...select(root, 'loginProvider').options].map((o) => text(o))).toEqual(['Corporate SSO', 'GitLab']);
    expect(select(root, 'loginProvider').value).toBe('corp');
    expect(select(root, 'ifUnknown').value).toBe('deny');
    expect(root.querySelector('[data-testid="ci-mapping-only"]')).toBeNull();
    type(select(root, 'ifUnknown'), 'mapping_only');
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="ci-mapping-only"]')!)).toContain('gets all of this mapping');
  });

  it('R-CI-024 a provider of another issuer is refused at its select, and an unknown account at the accounts', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', mapping: 'team-a-derived' },
      setup: (g) => {
        ci(g).mappings.push({ ...derivedMapping, grants: { ...derivedMapping.grants, serviceAccounts: [] } });
        ci(g).loginIssuers = { corp: 'https://login.example.com/realms/acme' };
      },
    });
    (root.querySelector('input[name="description"]') as HTMLInputElement).value = 'changed';
    root.querySelector('input[name="description"]')!.dispatchEvent(new Event('input', { bubbles: true }));
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    const field = select(root, 'loginProvider').closest('quader-select-field')!;
    expect(text(field)).toContain('belongs to another server than the CI system');
    expect(isOpen(root)).toBe(true);
  });

  it('R-CI-024 a first tick of the groups of a claim fills each field with its default, and an unanchored pattern is refused at its field', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', mapping: 'team-a-derived' },
      setup: (g) => ci(g).mappings.push({ ...derivedMapping, grants: { ...derivedMapping.grants, groupsFromClaim: undefined } }),
    });
    tick(root, 'ci-claim-groups').click();
    await settle(fixture);
    expect((root.querySelector('input[name="claimGroupsClaim"]') as HTMLInputElement).value).toBe('groups_direct');
    expect((root.querySelector('input[name="claimGroupsTemplate"]') as HTMLInputElement).value).toBe('gitlab-com-{{ value | slug }}');
    const allowed = root.querySelector('textarea[name="claimGroupsAllowed"]') as HTMLTextAreaElement;
    expect(allowed.value).toBe('gitlab-com-*');
    type(allowed, '*');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    expect(text(allowed.closest('quader-text-field')!)).toContain('needs a fixed part');
  });
});

describe('The claim tester’s groups of a claim (R-CI-024, R-UI-036)', () => {
  it('R-CI-024 each name the claim gave is a row with the group it adds or why it adds none, and the dry run says what it does not look up', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => (ci(g).mappings = [{ ...derivedMapping, match: { all: [{ claim: 'namespace_id', in: ['4711'] }] } }]),
    });
    type(root.querySelector('textarea#ci-t-claims') as HTMLTextAreaElement, JSON.stringify({ namespace_id: '4711', groups_direct: ['web', 'Ops', 'admins'] }));
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    // A row's words, without the icons' ligature names.
    const words = (e: Element): string => text(e).replace(/check_circle|cancel/g, '').trim();
    const rows = [...root.querySelectorAll('[data-testid="ci-test-claim-groups"] tbody tr')].map((r) => [words(r.querySelector('th')!), words(r.querySelector('td')!)]);
    expect(rows).toEqual([
      ['gitlab-com-web', 'Adds the group'],
      ['gitlab-com-ops', 'Adds the group'],
      ['gitlab-com-admins', 'Ignored no group has this name'],
    ]);
    expect(text(root.querySelector('[data-testid="ci-test-not-resolved"]')!)).toContain('neither the person who started the job nor the service accounts');
  });
});

/** The detail of one record, as the list opens it. */
async function detail(issuance: CiIssuance): Promise<HTMLElement> {
  const data: IssuanceDetailData = { issuance, withUsage: false };
  const { root } = await renderScreen(IssuanceDetailDialog, {
    providers: [
      { provide: DIALOG_DATA, useValue: data },
      { provide: DialogRef, useValue: { close: () => undefined } },
    ],
  });
  return root;
}

describe('What an issued token derived from the job’s subject (R-CI-024, R-UI-035)', () => {
  it('R-CI-024 an administrator reads the bound’s person, the service accounts, the groups of the claim and the names it ignored with their reason', async () => {
    const root = await detail(
      sampleIssuance({
        groups: [
          { id: 'g1', name: 'web-team', fromClaim: false },
          { id: 'g2', name: 'gitlab-com-web', fromClaim: true },
        ],
        derived: {
          triggeringUserBound: true,
          triggeringUser: { id: 'u1', name: 'alice' },
          serviceAccounts: [{ id: 's1', name: 'deploy-bot' }, { id: 's2', name: null }],
          claimGroupsIgnored: { names: [{ name: 'admins', reason: 'not_allowed' }], count: 3 },
        },
      }),
    );
    expect(text(root.querySelector('[data-testid="ci-issuance-bound"]')!)).toBe('What the person who started the job may do (alice)');
    expect(text(root.querySelector('[data-testid="ci-issuance-accounts"]')!)).toBe('deploy-bot, deleted service account');
    expect(text(root.querySelector('[data-testid="ci-issuance-claim-groups"]')!)).toBe('gitlab-com-web');
    expect([...root.querySelectorAll('[data-testid="ci-issuance-ignored"] li')].map((li) => text(li))).toEqual(['admins: no allowed pattern matches it', 'and 2 more']);
  });

  it('R-CI-024 a project’s record says only that the token is bound', async () => {
    const root = await detail(sampleIssuance({ derived: { triggeringUserBound: true, serviceAccounts: [] } }));
    expect(text(root.querySelector('[data-testid="ci-issuance-bound"]')!)).toBe('What the person who started the job may do');
    for (const id of ['ci-issuance-accounts', 'ci-issuance-claim-groups', 'ci-issuance-ignored']) expect(root.querySelector(`[data-testid="${id}"]`)).toBeNull();
  });

  it('R-CI-024 the list marks a bound token and no other', async () => {
    const { root } = await renderScreen(IssuancesPage, {
      setup: (g) =>
        (ci(g).issuances = [
          sampleIssuance({ derived: { triggeringUserBound: true, serviceAccounts: [] } }),
          sampleIssuance({ tokenId: '22222222-2222-4222-8222-222222222222' }),
        ]),
    });
    const marks = [...root.querySelectorAll('tbody tr')].map((r) => r.querySelector('[data-testid="ci-issuance-bound-mark"]') !== null);
    expect(marks).toEqual([true, false]);
  });
});

describe('The CI view of a mapping that follows the job’s subject (R-CI-024, R-CI-036)', () => {
  it('R-CI-024 its note says what the view does not count, and an edit from the view keeps the three as stored', () => {
    expect(derivedNotes(derivedMapping.grants)).toEqual([
      'Also gives what the service accounts deploy-bot may do and what the groups named in the claim groups_direct may do; not counted here.',
      'A job does only what the person who started it may do.',
    ]);
    expect(derivedNotes(sampleMapping().grants)).toEqual([]);
    const body = mappingInputOf(derivedMapping, { enabled: false });
    expect(body.grants.serviceAccounts).toEqual(['deploy-bot']);
    expect(body.grants.groupsFromClaim).toEqual(derivedMapping.grants.groupsFromClaim);
    expect(body.grants.triggeringUser).toEqual({ loginProvider: 'corp', ifUnknown: 'deny' });
  });
});
