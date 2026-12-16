import { describe, expect, it } from 'vitest';
import { CiApi, CiMapping } from '../../api/ci-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeCiApi, sampleIssuer, sampleMapping } from '../../api/testing/fakes-ci';
import { answerOf, buttonByText, expectAccessible, renderScreen, settle, text, waitUntil } from '../../testing/screen';
import { ProjectProvisioningList } from './project-provisioning-list';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const dialogs = (): HTMLElement[] => [...overlay().querySelectorAll<HTMLElement>('[role="dialog"]')];

const github = sampleIssuer({
  name: 'gh',
  kind: 'github',
  issuer: 'https://token.actions.githubusercontent.com',
  publicIssuer: true,
  pinClaims: ['repository_id', 'repository_owner_id', 'enterprise_id'],
  browseProvider: 'github',
});

/** The project web's choice of the GitHub issuer, pinned on its repository, branch and environment, as the picker writes it. */
function webChoice(over: Partial<CiMapping> = {}): CiMapping {
  return sampleMapping({
    name: 'web-infra',
    tier: 'project:web',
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
    labels: { '659921004': 'acme-corp/web-infra' },
    grants: {},
    provisioning: { projects: ['web'] },
    lastExchangeAt: '2026-12-10T08:00:00Z',
    chosenBy: { name: 'alice', owner: true },
    version: 2,
    ...over,
  });
}

/** The caller's role in web, without any capability. */
function member(role: 'owner' | 'maintainer') {
  return (get: Get): void => {
    (get(SessionApi) as FakeSessionApi).meResult = { roles: [], capabilities: [], principals: ['user:alice'], projects: [{ key: 'web', role }] };
  };
}

describe('Pipelines that administer a project (R-CI-041, R-UI-035)', () => {
  it('R-CI-041 a row names the pipeline, who chose it and its last exchange, and says when its Owner is no longer one', async () => {
    const { root } = await renderScreen(ProjectProvisioningList, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        member('owner')(g);
        ci(g).issuers.push(github);
        ci(g).mappings = [webChoice(), webChoice({ name: 'web-old', priority: 20, chosenBy: { name: 'bob', owner: false }, lastExchangeAt: null })];
      },
    });
    const rows = [...root.querySelectorAll('tbody tr:not(.expansion)')];
    expect(rows.map((r) => text(r.querySelector('th .name')!))).toEqual(['acme-corp/web-infra', 'acme-corp/web-infra']);
    expect([...rows[0]!.querySelectorAll('th .pins .dot-separated > *')].map((e) => text(e))).toEqual(['gh', 'branch main', 'environment production']);
    expect(rows.map((r) => text(r.querySelector('td [translate="no"]')!))).toEqual(['alice', 'bob']);
    expect(rows.map((r) => r.querySelector('[data-testid="project-provisioning-not-owner"]') !== null)).toEqual([false, true]);
    expect(text(rows[1]!.querySelector('[data-testid="project-provisioning-not-owner"]')!)).toContain(
      'No longer an Owner: the pipeline administers nothing until an Owner chooses it again.',
    );
    expect(rows[0]!.querySelector('quader-time-ago')).not.toBeNull();
    expect(text(rows[1]!)).toContain('Never');
    expect(text(root.querySelector('[data-testid="project-provisioning-may"]')!)).toContain('It never reaches another project or a setting of the installation.');
    expect(root.querySelector('[data-testid="project-provisioning-may"] a')!.getAttribute('href')).toBe('/docs/administer/provisioning-pipelines#a-pipeline-for-one-project');
    expect(root.querySelector('[data-testid="project-provisioning-choose"]')).not.toBeNull();
    await expectAccessible(root);
  });

  it('R-CI-041 a Maintainer reads the choices and neither chooses nor removes one; none reads as such', async () => {
    const { root } = await renderScreen(ProjectProvisioningList, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        member('maintainer')(g);
        ci(g).issuers.push(github);
        ci(g).mappings = [webChoice()];
      },
    });
    expect(root.querySelectorAll('tbody tr:not(.expansion)').length).toBe(1);
    expect(root.querySelector('[data-testid="project-provisioning-choose"]')).toBeNull();
    expect(text(root)).not.toContain('Remove');

    const empty = await renderScreen(ProjectProvisioningList, { inputs: { project: 'web' }, capabilities: [], setup: member('owner') });
    expect(text(empty.root)).toContain('No pipeline administers this project.');
  });

  it('R-CI-041 the dialog administers the project alone, with the project\'s Terraform repositories by key, and saves on the project\'s route', async () => {
    const { root, fixture, get } = await renderScreen(ProjectProvisioningList, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        member('owner')(g);
        ci(g).issuers = [github];
        ci(g).mappings = [sampleMapping({ name: 'web-publish', tier: 'project:web', issuer: 'gh', priority: 10 })];
        (g(RepositoriesApi) as FakeRepositoriesApi).repositories.push({ key: 'tf-web', project: 'web', class: 'local', format: 'terraform' });
      },
    });
    await answerOf(fixture, () => buttonByText(root, 'Choose a pipeline').click());
    const dialog = dialogs()[0]!;
    expect(text(dialog.querySelector('h2')!)).toBe('Choose a provisioning pipeline');
    // No choice of what it administers: one line says the project, the Owner's role and when it stops.
    expect(dialog.querySelector('input[value="all"]')).toBeNull();
    expect(text(dialog.querySelector('[data-testid="provisioning-project-line"]')!)).toContain('It administers web with your role Owner');
    expect(text(dialog.querySelector('[data-testid="provisioning-project-line"]')!)).toContain('It stops when you are no longer an Owner of it.');

    // On the host's clock: the picker focuses its first field when it opens, which reads that field's list after a timer.
    buttonByText(dialog, 'Pick from GitHub…').click();
    await settle(fixture);
    for (const [step, name] of [[0, 'acme'], [1, 'acme/app'], [2, 'main']] as const) {
      const input = overlay().querySelectorAll('quader-ci-pick-field')[step]!.querySelector('input') as HTMLInputElement;
      await answerOf(fixture, () => input.dispatchEvent(new Event('focus')));
      // The dialog focused its first field when it opened, as a browser does, and that field's list may still be on its way.
      const option = (): HTMLElement | undefined =>
        [...document.querySelectorAll<HTMLElement>('[role="option"]')].find((o) => text(o.querySelector('.primary')!) === name);
      await waitUntil(fixture, () => option() !== undefined, `the option ${name}`);
      option()!.click();
      await settle(fixture);
    }
    await answerOf(fixture, () => buttonByText(dialogs()[1]!, 'Use this pick').click());
    // The pick is the project's: its route turns it into the condition.
    expect(ci(get).picks.at(-1)!.project).toBe('web');
    expect((dialog.querySelector('textarea[name="provisioning-reads"]') as HTMLTextAreaElement).value).toBe('tf-web');
    expect(text(dialog)).toContain('The audit log names the pipeline ci:gh/web/');

    await answerOf(fixture, () => buttonByText(dialog, 'Choose').click());
    expect(ci(get).calls.some((c) => c.startsWith('putProjectProvisioning web gh/'))).toBe(true);
    const saved = ci(get).mappings.find((m) => m.provisioning && m.tier === 'project:web')!;
    expect(saved.provisioning).toEqual({ projects: ['web'] });
    expect(saved.grants.inline).toEqual([{ repositories: ['tf-web'], packages: { include: ['**'] }, actions: ['read'] }]);
    // The priority follows the project's mappings of the issuer, whose tier the choice shares.
    expect(saved.priority).toBe(20);
    expect(dialogs()).toEqual([]);
    expect(root.querySelectorAll('tbody tr:not(.expansion)').length).toBe(1);
  });

  it('R-CI-041 Remove asks first, ends the tokens and deletes on the project\'s route; a row\'s job is read on the project\'s route', async () => {
    const { root, fixture, get } = await renderScreen(ProjectProvisioningList, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        member('owner')(g);
        ci(g).issuers.push(github);
        ci(g).mappings = [webChoice()];
      },
    });
    await answerOf(fixture, () => root.querySelector<HTMLButtonElement>('[data-testid="project-provisioning-job-toggle"]')!.click());
    expect(ci(get).calls).toEqual(['provisioning snippet web gh/web-infra github-actions']);
    expect(root.querySelector('[data-testid="project-provisioning-job"] quader-code-window')).not.toBeNull();

    await answerOf(fixture, () => buttonByText(root, 'Remove').click());
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(ask)).toContain('Stop acme-corp/web-infra administering web?');
    expect(text(ask)).toContain('What it changed in the project stays.');
    await answerOf(fixture, () => buttonByText(ask, 'Remove').click());
    expect(ci(get).calls.at(-1)).toBe('deleteProjectProvisioning web gh/web-infra');
    expect(text(root)).toContain('No pipeline administers this project.');
  });
});
