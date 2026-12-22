import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { describe, expect, it, vi } from 'vitest';
import { CiApi } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeCiApi, sampleDelegation, sampleMapping } from '../../api/testing/fakes-ci';
import { Navigation, areaItems } from '../../core/navigation';
import { answerOf, buttonByText, choosePrincipal, expectAccessible, helpSigns, renderScreen, settle, text, type, typeInto } from '../../testing/screen';
import { ClaimTester } from './claim-tester';
import { DelegateCi } from './delegate-ci';
import { DelegationForm } from './delegation-form';
import { DelegationList } from './delegation-list';
import { MappingEditor } from './mapping-editor';
import { MappingList } from './mapping-list';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

const TEAM_A = sampleDelegation();
const PRIYA = sampleDelegation({
  id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d22',
  tier: 'delegation:0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1d22',
  delegate: 'user:priya',
  allowedRepositoryIds: [],
  allowedTenantIds: ['4711'],
  allowedRepositories: ['web/assets', 'web/npm-internal'],
  allowedActions: ['read'],
  maxTtlSeconds: null,
  description: '',
});
/** A mapping of team A's delegation that publishes: a narrowing that drops deploy leaves it outside. */
const PUBLISH = sampleMapping({
  name: 'portal-publish',
  tier: TEAM_A.tier,
  delegation: TEAM_A.id,
  priority: 10,
  match: { all: [{ claim: 'project_id', in: ['4242'] }, { claim: 'ref_protected', equals: true }] },
  grants: { policies: [], groups: [], inline: [{ repositories: ['web/npm-team-a'], actions: ['read', 'deploy'] }] },
  maxTtlSeconds: 900,
});

/** The fake service with the two delegations and the publishing mapping of team A beside the system mapping. */
function delegations(get: Get): void {
  ci(get).delegations = [TEAM_A, PRIYA];
  ci(get).mappings = [sampleMapping(), PUBLISH];
}

/** A user without any capability whose group team-a is the delegate of TEAM_A (authz/me `ciDelegations`). */
function delegate(get: Get): void {
  delegations(get);
  (get(SessionApi) as FakeSessionApi).meResult = {
    capabilities: [],
    principals: ['user:tom', 'group:team-a'],
    ciDelegations: [{ issuer: 'gitlab-com', id: TEAM_A.id }],
  };
}

describe('The Delegations tab of an issuer (R-UI-035, R-CI-023)', () => {
  it('R-CI-023 one row per delegation: the delegate, its IDs, repositories, actions, lifetime and number of mappings', async () => {
    const { root } = await renderScreen(DelegationList, { inputs: { issuer: 'gitlab-com' }, setup: delegations });
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(2);
    const [team, priya] = rows.map((r) => text(r)) as [string, string];
    expect(team).toContain('team-a');
    expect(team).toContain('project_id 4242');
    expect(team).toContain('web/npm-team-*');
    expect(team).toContain('read, deploy');
    expect(team).toContain('15 minutes');
    expect(text(rows[0]!.querySelectorAll('td.num')[1]!)).toBe('1');
    expect(priya).toContain('priya');
    expect(priya).toContain('namespace_id 4711');
    expect(priya).toContain('web/assetsweb/npm-internal');
    expect(root.querySelector('a[href="/admin/ci/gitlab-com/delegations/new"]')).toBeTruthy();
    expect(helpSigns(root).map(([name]) => name)).toContain('About the column Delegate');
    await expectAccessible(root);
  });

  it('R-CI-023 without delegations the tab says who writes the mappings; a deleted delegate is "No delegate" with its help', async () => {
    const empty = await renderScreen(DelegationList, { inputs: { issuer: 'gitlab-com' } });
    expect(text(empty.root)).toContain('No delegation. Only the administrators write the mappings of this issuer.');
    const gone = await renderScreen(DelegationList, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => void (ci(g).delegations = [{ ...TEAM_A, delegate: null }]),
    });
    expect(text(gone.root.querySelector('tbody th')!)).toContain('No delegate');
    expect(helpSigns(gone.root).map(([name]) => name)).toContain('About No delegate');
  });

  it('R-CI-023 Delete asks first and names the mappings it takes with it, then deletes the delegation and its mappings', async () => {
    const { root, fixture, get } = await renderScreen(DelegationList, { inputs: { issuer: 'gitlab-com' }, setup: delegations });
    root.querySelector<HTMLButtonElement>('button[aria-label="Actions for the delegation to team-a"]')!.click();
    await settle(fixture);
    const items = [...overlay().querySelectorAll('.menu-item')];
    expect(items.map((i) => text(i))).toEqual(['Edit', 'Delete']);
    expect(items[0]!.getAttribute('href')).toBe(`/admin/ci/gitlab-com/delegations/${TEAM_A.id}`);
    await answerOf(fixture, () => (items[1] as HTMLButtonElement).click());
    const dialog = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(dialog)).toContain('Delete the delegation to team-a?');
    expect(text(dialog)).toContain('Its mapping is deleted with it, and the tokens issued through it are revoked at once');
    expect(text(dialog)).toContain('portal-publish');
    await answerOf(fixture, () => buttonByText(dialog, 'Delete delegation').click());
    expect(ci(get).calls).toContain(`deleteDelegation gitlab-com ${TEAM_A.id}`);
    expect(ci(get).mappings.map((m) => m.name)).toEqual(['team-a-release']);
    expect([...root.querySelectorAll('tbody tr')]).toHaveLength(1);
  });

  it('R-CI-023 a reader of ci:read sees the delegations and opens one, and is offered no change', async () => {
    const { root } = await renderScreen(DelegationList, { inputs: { issuer: 'gitlab-com' }, capabilities: ['ci:read'], setup: delegations });
    expect(root.querySelector('a[href="/admin/ci/gitlab-com/delegations/new"]')).toBeNull();
    expect(root.querySelector('button[aria-label^="Actions for"]')).toBeNull();
    expect(text(root)).toContain('Read only: changing this needs the permission ci:write');
    expect(root.querySelector(`td.actions a[href="/admin/ci/gitlab-com/delegations/${TEAM_A.id}"]`)).toBeTruthy();
  });
});

describe('The form of a delegation (R-UI-035, R-CI-023)', () => {
  it('R-CI-023 a new delegation starts with read and deploy and the default lifetime in the field, and saves what the form shows', async () => {
    const { root, fixture, get } = await renderScreen(DelegationForm, { inputs: { issuer: 'gitlab-com' } });
    expect(text(root.querySelector('h1')!)).toBe('New delegation');
    expect(root.querySelector<HTMLInputElement>('input[name="maxTtlSeconds"]')!.value).toBe('900');
    expect(text(root)).toContain('15 minutes. A mapping of the delegation that names no lifetime takes this one.');
    const checked = [...root.querySelectorAll('quader-checkbox')].filter((c) => c.querySelector('input')!.checked).map((c) => text(c));
    expect(checked).toEqual(['read', 'deploy']);
    expect([...root.querySelectorAll('quader-checkbox')].map((c) => text(c))).not.toContain('manage');
    // The IDs are named as the CI system names them, with the claim a mapping pins.
    expect(text(root)).toContain('Project IDs');
    expect(text(root)).toContain('One project_id per line.');
    expect(text(root)).toContain('One namespace_id per line: every repository below it.');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    await choosePrincipal(fixture, root, 'User or group', 'leads', 'web-leads');
    type(root.querySelector('textarea[name="repositoryIds"]') as HTMLTextAreaElement, '4242\n4243');
    typeInto(root, 'Repositories', 'web/npm-team-*');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Create delegation').click());
    const created = ci(get).delegations[0]!;
    expect(created.delegate).toBe('group:web-leads');
    expect(created.allowedRepositoryIds).toEqual(['4242', '4243']);
    expect(created.allowedRepositories).toEqual(['web/npm-team-*']);
    expect(created.allowedActions).toEqual(['read', 'deploy']);
    expect(created.maxTtlSeconds).toBe(900);
    expect(navigate).toHaveBeenCalledWith(['/admin/ci', 'gitlab-com'], { queryParams: { tab: 'delegations' } });
    await expectAccessible(root);
  });

  it('R-CI-023 a narrowing that would leave a mapping outside names that mapping, as a link to it', async () => {
    const { root, fixture, get } = await renderScreen(DelegationForm, { inputs: { issuer: 'gitlab-com', delegation: TEAM_A.id }, setup: delegations });
    expect(text(root.querySelector('h1')!)).toBe('Delegation to team-a');
    const deploy = [...root.querySelectorAll('quader-checkbox')].find((c) => text(c) === 'deploy')!.querySelector('input')!;
    deploy.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save delegation').click());
    const outside = root.querySelector('[data-testid="ci-delegation-outside"]') as HTMLElement;
    expect(text(outside)).toContain('These mappings of the delegation would fall outside it.');
    const link = outside.querySelector('a')!;
    expect(text(link)).toBe('portal-publish');
    expect(link.getAttribute('href')).toBe(`/admin/ci/gitlab-com/mappings/portal-publish?delegation=${TEAM_A.id}`);
    expect(text(root)).toContain('The change would leave mappings of the delegation outside it. Change or delete them first.');
    expect(ci(get).delegations.find((d) => d.id === TEAM_A.id)!.allowedActions).toEqual(['read', 'deploy']);
    await expectAccessible(root);
  });

  it('R-CI-023 a refused field says why at the field and in the summary', async () => {
    const { root, fixture, get } = await renderScreen(DelegationForm, { inputs: { issuer: 'gitlab-com', delegation: TEAM_A.id }, setup: delegations });
    ci(get).failure = new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/allowedActions/0', code: 'invalid_value', reason: 'refused', problem: 'action_not_allowed' }] }, 'r');
    typeInto(root, 'Description', 'Changed');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save delegation').click());
    expect(text(root.querySelector('quader-error-summary')!)).toContain('Actions');
    expect(root.querySelector('.actions-set .field-error')).toBeTruthy();
  });
});

describe("The delegate's CI mappings (R-UI-035, R-CI-023)", () => {
  it('R-UI-035 the home side bar offers CI mappings to a delegate only', async () => {
    await renderScreen(DelegateCi, { setup: delegate });
    const items = TestBed.inject(Navigation).areas().flatMap((a) => areaItems(a));
    expect(items.find((i) => i.route === '/ci')?.label).toBe('CI mappings');
    await renderScreen(DelegateCi, { capabilities: [] });
    expect(TestBed.inject(Navigation).areas().flatMap((a) => areaItems(a)).some((i) => i.route === '/ci')).toBe(false);
  });

  it('R-CI-023 the page shows what the delegation allows and its mappings, which open the delegate\'s own routes', async () => {
    const { root } = await renderScreen(DelegateCi, { setup: delegate });
    const card = root.querySelector('[data-testid="ci-delegation-card"]') as HTMLElement;
    expect(text(card.querySelector('h2')!)).toBe('gitlab-com');
    expect(text(card)).toContain('project_id 4242');
    expect(text(card)).toContain('web/npm-team-*');
    expect(text(card)).toContain('read, deploy');
    expect(text(card)).toContain('15 minutes');
    const rows = [...card.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(1);
    expect(rows[0]!.querySelector('th a')!.getAttribute('href')).toBe(`/ci/mappings/portal-publish?issuer=gitlab-com&delegation=${TEAM_A.id}`);
    // The list of a delegation has no tier column: every row is of the delegation's tier.
    expect([...card.querySelectorAll('thead th')].map((t) => text(t))).not.toContain('Tier');
    expect(card.querySelector(`a[href="/ci/mappings/new?issuer=gitlab-com&delegation=${TEAM_A.id}"]`)).toBeTruthy();
    expect(card.querySelector(`a[href="/ci/test?issuer=gitlab-com&delegation=${TEAM_A.id}"]`)).toBeTruthy();
    expect(text(card)).not.toContain('Read only:');
    await expectAccessible(root);
  });

  it('R-CI-023 a new mapping starts inside the delegation and offers only its IDs, repositories and actions, no policies and no groups', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', delegation: TEAM_A.id, delegate: true },
      setup: delegate,
    });
    expect(text(root)).toContain('Reads as: project_id in [4242]');
    expect(text(root.querySelector('[data-testid="ci-delegation-pins"]')!)).toContain("The delegation's project_id:");
    expect(root.querySelector('quader-ci-name-picker')).toBeNull();
    expect(root.querySelector('quader-principal-field')).toBeNull();
    expect(text(root)).toContain('A mapping of a delegation grants inline only');
    expect(root.querySelector<HTMLTextAreaElement>('textarea[name="repositories-0"]')!.value).toBe('web/npm-team-*');
    expect([...root.querySelectorAll('.actions-set quader-checkbox')].map((c) => text(c))).toEqual(['read', 'deploy']);
    expect(text(root)).toContain("One of the delegation's repositories, or a repository one of them covers, per line. No template.");
    expect(root.querySelector<HTMLInputElement>('input[name="maxTtlSeconds"]')!.value).toBe('900');
    expect(text(root)).not.toContain('Read only:');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    typeInto(root, 'Name', 'portal-read');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(ci(get).calls).toContain(`createMapping delegation:${TEAM_A.id} gitlab-com/portal-read`);
    expect(navigate).toHaveBeenCalledWith(
      ['/ci', 'mappings', 'portal-read'],
      expect.objectContaining({ queryParams: { issuer: 'gitlab-com', delegation: TEAM_A.id } }),
    );
    await expectAccessible(root);
  });

  it('R-CI-023 a 403 outside_delegation says at each member it names what the delegation allows there', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', mapping: 'portal-publish', delegation: TEAM_A.id, delegate: true },
      setup: delegate,
    });
    ci(get).failure = new ApiError(
      403,
      {
        code: 'outside_delegation',
        errors: [
          { pointer: '/match', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: 'x' },
          { pointer: '/grants/inline/0/repositories/0', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: 'x' },
          { pointer: '/grants/inline/0/actions/1', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: 'x' },
          { pointer: '/maxTtlSeconds', code: 'invalid_value', reason: 'refused', problem: 'outside_delegation', detail: 'x' },
        ],
      },
      'r',
    );
    typeInto(root, 'Description', 'Changed');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    const summary = text(root.querySelector('quader-error-summary')!);
    expect(summary).toContain("The condition must pin one of the delegation's IDs at its top, with equals or in: project_id 4242.");
    const grant = root.querySelector('.inline-grant') as HTMLElement;
    expect(text(grant)).toContain('The delegation grants on web/npm-team-* only.');
    expect(text(grant.querySelector('.actions-set')!)).toContain('The delegation allows these actions only: read, deploy.');
    // The condition's sentence stands once, under its top group Match, not again above the builder.
    const condition = root.querySelector('section[aria-labelledby="ci-m-condition"]')!;
    expect([...condition.querySelectorAll('.field-error')].map((p) => text(p))).toEqual([
      "The condition must pin one of the delegation's IDs at its top, with equals or in: project_id 4242.",
    ]);
    const groupError = condition.querySelector('quader-ci-condition-builder .group .field-error')!;
    // Read with the top group's select Match (R-UI-044).
    expect(condition.querySelector('quader-ci-condition-builder .group-head select')!.getAttribute('aria-describedby')).toBe(groupError.id);
    expect(summary).toContain('The delegation allows a token lifetime of 15 minutes at most.');
    // The pin's one click adds a delegation's ID to the condition's top-level pin.
    buttonByText(root.querySelector('[data-testid="ci-delegation-pins"]')!, '4242').click();
    await settle(fixture);
    expect(text(root)).toContain('Reads as: project_id in [4242] and ref_protected = true');
  });

  it('R-CI-023 the claim tester runs over the delegation\'s tier with the delegation\'s issuer', async () => {
    const { root, fixture, get } = await renderScreen(ClaimTester, {
      inputs: { issuer: 'gitlab-com', delegation: TEAM_A.id, delegate: true, mapping: 'portal-publish' },
      setup: delegate,
    });
    expect(text(root.querySelector('.subject')!)).toContain('Delegation');
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    expect(ci(get).evaluations.at(-1)).toEqual(expect.objectContaining({ issuer: 'gitlab-com', project: null, delegation: TEAM_A.id }));
    expect(text(root)).toContain('portal-publish');
  });
});

describe("An issuer's mappings of a delegation (R-UI-035, R-CI-023)", () => {
  it("R-CI-023 a delegation's row is marked Delegation and opens the administrator's editor of that tier", async () => {
    const { root } = await renderScreen(MappingList, { inputs: { issuer: 'gitlab-com' }, setup: delegations });
    const row = [...root.querySelectorAll('tbody tr')].find((r) => text(r).includes('portal-publish'))!;
    expect(text(row)).toContain('Delegation');
    expect(row.querySelector('th a')!.getAttribute('href')).toBe(`/admin/ci/gitlab-com/mappings/portal-publish?delegation=${TEAM_A.id}`);
  });

  it('R-CI-027 the delegate reads its mapping\'s CI snippet through the delegation\'s tier', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', mapping: 'portal-publish', delegation: TEAM_A.id, delegate: true },
      setup: delegate,
    });
    await answerOf(fixture, () => buttonByText(root, 'CI snippet').click());
    expect(ci(get).calls).toContain(`snippet delegation:${TEAM_A.id} gitlab-com/portal-publish`);
    expect(text(root.querySelector('#ci-m-snippet')!)).toContain('id_tokens');
  });

  it("R-CI-023 an administrator's editor of a delegated mapping reads and saves it in the delegation's tier", async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', mapping: 'portal-publish', delegation: TEAM_A.id },
      setup: delegations,
    });
    expect(root.querySelector<HTMLInputElement>('input[name="description"]')).toBeTruthy();
    typeInto(root, 'Description', 'Changed by an administrator');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    expect(ci(get).calls).toContain(`replaceMapping delegation:${TEAM_A.id} gitlab-com/portal-publish`);
    expect(root.querySelector(`a[href="/admin/ci/gitlab-com/test?mapping=portal-publish&delegation=${TEAM_A.id}"]`)).toBeTruthy();
  });
});
