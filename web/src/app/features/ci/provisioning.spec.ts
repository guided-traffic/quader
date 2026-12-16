import { describe, expect, it } from 'vitest';
import { CiApi, CiMapping } from '../../api/ci-api';
import { ApiError } from '../../api/problem';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeCiApi, sampleIssuer, sampleMapping, sampleProfiles } from '../../api/testing/fakes-ci';
import { answerOf, buttonByText, expectAccessible, renderScreen, settle, text, waitUntil } from '../../testing/screen';
import { factsOf } from './ci-profiles';
import { saveMapping } from './ci-view-dialogs';
import { mappingInputOf } from './ci-view-model';
import { ProvisioningList } from './provisioning-list';
import { choiceWords, provisioningInput, suggestedName } from './provisioning-words';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const dialogs = (): HTMLElement[] => [...overlay().querySelectorAll<HTMLElement>('[role="dialog"]')];
const ADMIN = ['ci:read', 'ci:write', 'roles:read', 'roles:write'];

const github = sampleIssuer({
  name: 'gh',
  kind: 'github',
  issuer: 'https://token.actions.githubusercontent.com',
  publicIssuer: true,
  pinClaims: ['repository_id', 'repository_owner_id', 'enterprise_id'],
  browseProvider: 'github',
});

/** A choice of the GitHub issuer, pinned on its repository, branch and environment, as the picker writes it. */
function ghChoice(over: Partial<CiMapping> = {}): CiMapping {
  return sampleMapping({
    name: 'infra-terraform-production',
    tier: 'provisioning',
    issuer: 'gh',
    priority: 10,
    match: {
      all: [
        { claim: 'repository_id', equals: '659921004' },
        { claim: 'ref', equals: 'refs/heads/main' },
        { claim: 'ref_protected', equals: true },
        { claim: 'environment', equals: 'production' },
      ],
    },
    labels: { '659921004': 'acme-corp/infra-terraform' },
    grants: {},
    provisioning: { projects: 'all' },
    lastExchangeAt: '2026-12-10T08:00:00Z',
    version: 4,
    ...over,
  });
}

/** A choice of the GitLab issuer of two projects, without an environment, that never exchanged. */
const glChoice = (): CiMapping =>
  sampleMapping({
    name: 'portal',
    tier: 'provisioning',
    issuer: 'gitlab-com',
    priority: 10,
    match: { all: [{ claim: 'project_id', equals: '4242' }, { claim: 'ref', equals: 'main' }, { claim: 'ref_protected', equals: true }] },
    labels: { '4242': 'acme/customer-portal' },
    grants: {},
    provisioning: { projects: ['web', 'team-*'] },
    lastExchangeAt: null,
  });

/** Opens a step of the picker's dialog and takes the option of that name. */
async function choose(fixture: Parameters<typeof settle>[0], step: number, name: string): Promise<void> {
  const input = overlay().querySelectorAll('quader-ci-pick-field')[step]!.querySelector('input') as HTMLInputElement;
  await answerOf(fixture, () => input.dispatchEvent(new Event('focus')));
  // The dialog focused its first field when it opened, as a browser does, and that field's list may still be on its way.
  const option = (): HTMLElement | undefined =>
    [...document.querySelectorAll<HTMLElement>('[role="option"]')].find((o) => text(o.querySelector('.primary')!) === name);
  await waitUntil(fixture, () => option() !== undefined, `the option ${name}`);
  option()!.click();
  await settle(fixture);
}

describe('Provisioning pipelines (R-CI-040, R-UI-035)', () => {
  it('R-CI-040 a row names the pipeline, its branch and environment, what it administers and its last exchange; empty, nothing provisions', async () => {
    const { root } = await renderScreen(ProvisioningList, {
      capabilities: ADMIN,
      setup: (g) => {
        ci(g).issuers.push(github);
        ci(g).mappings = [ghChoice(), glChoice()];
      },
    });
    expect(text(root.querySelector('h1')!)).toBe('Provisioning pipelines 2');
    const rows = [...root.querySelectorAll('tbody tr:not(.expansion)')];
    // Sorted by issuer: gh before gitlab-com.
    expect(rows.map((r) => text(r.querySelector('th .name')!))).toEqual(['acme-corp/infra-terraform', 'acme/customer-portal']);
    expect(rows.map((r) => [...r.querySelectorAll('th .pins .dot-separated > *')].map((e) => text(e)))).toEqual([
      ['gh', 'branch main', 'environment production'],
      ['gitlab-com', 'branch main'],
    ]);
    // Only the choice without an environment says that every job of its branch provisions.
    expect(rows.map((r) => r.querySelector('[data-testid="provisioning-no-environment"]') !== null)).toEqual([false, true]);
    expect(text(rows[1]!.querySelector('[data-testid="provisioning-no-environment"]')!)).toContain('Every job of this branch provisions. Pin an environment to let only the deployment job do it.');
    expect(rows.map((r) => text(r.querySelector('td.scope')!))).toEqual(['All configuration', 'Projects web, team-*']);
    expect(rows[0]!.querySelector('quader-time-ago')).not.toBeNull();
    expect(text(rows[1]!)).toContain('Never');
    // What such a pipeline may do and never does, once above the list, with the manual's page.
    expect(text(root.querySelector('[data-testid="provisioning-may"]')!)).toContain('It never reads artifacts beyond what its choice reads, issues a token, binds a role or runs maintenance.');
    expect(root.querySelector('[data-testid="provisioning-may"] a')!.getAttribute('href')).toBe('/docs/administer/provisioning-pipelines');
    await expectAccessible(root);

    const empty = await renderScreen(ProvisioningList, { capabilities: ADMIN });
    expect(text(empty.root)).toContain('No pipeline provisions this installation.');
    expect(ci(empty.get).calls).toEqual([]);
  });

  it('R-CI-040 the dialog saves the pick with All configuration and the Terraform repositories, and shows the warning of the save', async () => {
    const { root, fixture, get } = await renderScreen(ProvisioningList, {
      capabilities: ADMIN,
      setup: (g) => {
        ci(g).issuers = [github];
        ci(g).mappings = [ghChoice({ name: 'app' })];
        (g(RepositoriesApi) as FakeRepositoriesApi).repositories.push({ key: 'tf-modules', project: 'platform', class: 'local', format: 'terraform' });
      },
    });
    await answerOf(fixture, () => buttonByText(root, 'Choose a pipeline').click());
    const dialog = dialogs()[0]!;
    expect(text(dialog.querySelector('h2')!)).toBe('Choose a provisioning pipeline');
    // The one issuer is chosen, All configuration is the value of the scope, nothing can be saved before the pick.
    expect((dialog.querySelector('select[name="issuer"]') as HTMLSelectElement).value).toBe('gh');
    expect((dialog.querySelector('input[value="all"]') as HTMLInputElement).checked).toBe(true);
    expect((buttonByText(dialog, 'Choose') as HTMLButtonElement).disabled).toBe(true);

    // On the host's clock: the picker focuses its first field when it opens, which reads that field's list after a timer.
    buttonByText(dialog, 'Pick from GitHub…').click();
    await settle(fixture);
    await choose(fixture, 0, 'acme');
    await choose(fixture, 1, 'acme/app');
    await choose(fixture, 2, 'main');
    await answerOf(fixture, () => buttonByText(dialogs()[1]!, 'Use this pick').click());
    // A provisioning pick is pinned like a write: the protected branch (Q-CI-122).
    expect(ci(get).picks.at(-1)!.pick).toEqual({ write: true, repository: { id: '812734', path: 'acme/app' }, branch: 'main' });
    expect(text(dialog.querySelector('[data-testid="provisioning-picked"]')!)).toContain('acme/app · branch main');
    expect(dialog.querySelector('[data-testid="provisioning-dialog-no-environment"]')).not.toBeNull();
    // The name from the pick, unique among the issuer's choices; the Terraform repository filled in as what it also reads.
    expect((dialog.querySelector('input[name="provisioning-name"]') as HTMLInputElement).value).toBe('app-2');
    expect((dialog.querySelector('textarea[name="provisioning-reads"]') as HTMLTextAreaElement).value).toBe('platform/tf-modules');

    await answerOf(fixture, () => buttonByText(dialog, 'Choose').click());
    expect(ci(get).calls).toContain('putProvisioning gh/app-2');
    expect(ci(get).ifMatch).toEqual([]);
    const saved = ci(get).mappings.find((m) => m.name === 'app-2')!;
    expect(saved.provisioning).toEqual({ projects: 'all' });
    expect(saved.labels).toEqual({ '812734': 'acme/app' });
    expect(saved.grants.inline).toEqual([{ repositories: ['platform/tf-modules'], packages: { include: ['**'] }, actions: ['read'] }]);
    expect(saved.priority).toBe(20);
    expect(saved.maxTtlSeconds).toBe(900);
    // The server's warning stays in the dialog, in the screen's words, until Done.
    expect(text(dialog)).toContain('Saved, with warnings');
    expect(text(dialog)).toContain('The choice pins no environment (environment): every job of the branch provisions when it asks for admin.');
    await answerOf(fixture, () => buttonByText(dialog, 'Done').click());
    expect(dialogs()).toEqual([]);
    expect([...root.querySelectorAll('tbody th')].map((th) => text(th.querySelector('.name')!))).toEqual(['acme-corp/infra-terraform', 'acme/app']);
  });

  it('R-CI-040 Remove asks first and says that the choice\'s tokens end, then deletes it with the row\'s ETag', async () => {
    const { root, fixture, get } = await renderScreen(ProvisioningList, {
      capabilities: ADMIN,
      setup: (g) => {
        ci(g).issuers.push(github);
        ci(g).mappings = [ghChoice()];
      },
    });
    await answerOf(fixture, () => buttonByText(root, 'Remove').click());
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(ask)).toContain('Stop acme-corp/infra-terraform provisioning this installation?');
    expect(text(ask)).toContain('Its tokens end at once, also the token of a job that runs now.');
    await answerOf(fixture, () => buttonByText(ask, 'Remove').click());
    expect(ci(get).calls).toEqual(['deleteProvisioning gh/infra-terraform-production']);
    expect(text(root)).toContain('No pipeline provisions this installation.');
  });

  it('R-TFP-012 a row opens its job for the issuer\'s CI system: one line of what to do with it and the file, read on opening', async () => {
    const { root, fixture, get } = await renderScreen(ProvisioningList, {
      capabilities: ADMIN,
      setup: (g) => {
        ci(g).issuers.push(github);
        ci(g).mappings = [ghChoice(), glChoice()];
        ci(g).snippets.set('gh/infra-terraform-production/provisioning', 'name: provision\njobs:\n  provision:\n    environment: production\n');
      },
    });
    const toggles = [...root.querySelectorAll<HTMLButtonElement>('[data-testid="provisioning-job-toggle"]')];
    expect(toggles.map((b) => b.getAttribute('aria-label'))).toEqual(['Pipeline job of acme-corp/infra-terraform', 'Pipeline job of acme/customer-portal']);
    expect(toggles.map((b) => b.getAttribute('aria-expanded'))).toEqual(['false', 'false']);
    // Closed, nothing is read and nothing of the job is shown.
    expect(ci(get).calls).toEqual([]);
    expect(root.querySelector('[data-testid="provisioning-job"]')).toBeNull();

    await answerOf(fixture, () => toggles[0]!.click());
    expect(toggles[0]!.getAttribute('aria-expanded')).toBe('true');
    expect(ci(get).calls).toEqual(['provisioning snippet gh/infra-terraform-production github-actions']);
    const job = root.querySelector('[data-testid="provisioning-job"]')!;
    expect(text(job.querySelector('.job-line')!)).toContain('Add this job to .github/workflows/provision.yml of the repository with the Terraform files');
    const window = job.querySelector('quader-code-window')!;
    expect(text(window.querySelector('.tab-title')!)).toBe('provision.yml');
    expect(text(window.querySelector('pre')!)).toContain('environment: production');
    expect(document.getElementById(toggles[0]!.getAttribute('aria-controls')!)!.classList.contains('open')).toBe(true);

    // The GitLab issuer's job is the .gitlab-ci.yml fragment; a failure says so and reads again on Retry.
    ci(get).failure = new ApiError(500, { code: 'internal' }, 'r', null, { call: { method: 'GET', path: '/api/v1/ci/issuers/gitlab-com/snippets/gitlab-ci' } });
    await answerOf(fixture, () => toggles[1]!.click());
    const second = root.querySelectorAll('[data-testid="provisioning-job"]')[1]!;
    expect(second.querySelector('quader-error-notice')).not.toBeNull();
    await answerOf(fixture, () => buttonByText(second as HTMLElement, 'Retry').click());
    expect(text(second.querySelector('.tab-title')!)).toBe('.gitlab-ci.yml');
    expect(text(second.querySelector('pre')!)).toContain('terraform apply -input=false quader.tfplan');
    await expectAccessible(root);

    // Closed again, the region hides it.
    await answerOf(fixture, () => toggles[0]!.click());
    expect(toggles[0]!.getAttribute('aria-expanded')).toBe('false');
    expect(root.querySelectorAll('[data-testid="provisioning-job"]').length).toBe(1);
  });

  it('R-CI-040 a reader without roles:write sees the choices and why it cannot choose or remove one', async () => {
    const { root } = await renderScreen(ProvisioningList, {
      capabilities: ['ci:read', 'ci:write'],
      setup: (g) => {
        ci(g).issuers.push(github);
        ci(g).mappings = [ghChoice()];
      },
    });
    expect((buttonByText(root, 'Choose a pipeline') as HTMLButtonElement).disabled).toBe(true);
    expect(text(root)).toContain('Read only: changing this needs the permission roles:write');
    expect(root.querySelectorAll('td.actions').length).toBe(0);
  });

  it('R-CI-040 the body of a choice of projects, the suggested name, and the words of a choice', () => {
    const picked = { match: ghChoice().match, labels: { '659921004': 'acme-corp/infra-terraform' } };
    expect(
      provisioningInput({ name: 'infra', priority: 10, picked, projects: ['web', 'team-*'], reads: [], maxTtlSeconds: null, description: '' }),
    ).toEqual({
      name: 'infra',
      description: '',
      priority: 10,
      enabled: true,
      match: picked.match,
      labels: picked.labels,
      grants: {},
      maxTtlSeconds: null,
      provisioning: { projects: ['web', 'team-*'] },
    });
    expect(suggestedName({ pipeline: 'acme-corp/Infra Terraform', environment: 'production' }, [])).toBe('infra-terraform-production');
    expect(suggestedName({ pipeline: 'acme/app', environment: null }, ['app', 'app-2'])).toBe('app-3');
    expect(suggestedName({ pipeline: '{9e0c8b60}', environment: null }, [])).toBe('9e0c8b60');
    const facts = factsOf(sampleProfiles(), github);
    expect(choiceWords(ghChoice(), facts)).toEqual({ pipeline: 'acme-corp/infra-terraform', branch: 'main', environment: 'production' });
    // A condition the API wrote without the issuer's pin names the choice.
    expect(choiceWords(ghChoice({ match: { claim: 'sub', equals: 'repo:x' } }), facts).pipeline).toBe('infra-terraform-production');
  });

  it("R-CI-040 the CI view replaces a choice through its own route and keeps what it administers", async () => {
    const api = new FakeCiApi();
    api.issuers.push(github);
    const m = ghChoice({ provisioning: { projects: ['web'] }, version: 1 });
    api.mappings = [m];
    await saveMapping(api, m, mappingInputOf(m, { enabled: false }), '"1"');
    expect(api.calls).toEqual(['putProvisioning gh/infra-terraform-production']);
    expect(api.mappings[0]!.enabled).toBe(false);
    expect(api.mappings[0]!.provisioning).toEqual({ projects: ['web'] });
  });
});

