import { describe, expect, it } from 'vitest';
import { CiApi } from '../../api/ci-api';
import { FakeCiApi, sampleMapping } from '../../api/testing/fakes-ci';
import { answerOf, buttonByText, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { CiView } from './ci-view';
import { pipelineName, pipelinePins, reachText, withoutGrant, withoutSelector } from './ci-view-model';
import { PipelineList } from './pipeline-list';
import { RepositoryReachList, pipelineKeyLabel } from './repository-reach-list';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

/** Two mappings of gitlab-com: team-a-release (a policy and an inline grant that deploys) and a read-only one of the project web. */
function twoMappings(g: Get): void {
  ci(g).mappings = [
    sampleMapping(),
    sampleMapping({
      name: 'web-docs-read',
      tier: 'project:web',
      project: 'web',
      priority: 10,
      match: { all: [{ claim: 'project_id', equals: '4712' }] },
      grants: { policies: [], groups: [], inline: [{ repositories: ['web/docs', 'web/npm'], packages: { include: ['*'] }, actions: ['read'] }] },
    }),
  ];
}

describe('The CI view by pipeline (R-UI-279, R-CI-036)', () => {
  it('R-UI-279 one table per issuer; a row names the pipeline, its mappings and what they give together; opened, each grant', async () => {
    const { root, fixture } = await renderScreen(PipelineList, { setup: twoMappings });
    expect([...root.querySelectorAll('section.issuer-group h3')].map((h) => text(h))).toEqual(['gitlab-comGitLab']);
    const rows = [...root.querySelectorAll('tbody > tr:not(.expansion)')];
    expect(rows).toHaveLength(2);
    expect(text(rows[0]!.querySelector('th')!)).toContain('Every project of group 4711');
    expect(text(rows[0]!)).toContain('deploy, read');
    expect(text(rows[0]!)).toContain('1 repository');
    expect(text(rows[1]!)).toContain('web/web-docs-read');
    // Opened, the row lists each grant with its source, its actions and its repositories, and links to the whole.
    rows[0]!.querySelector<HTMLButtonElement>('th button[aria-expanded]')!.click();
    await settle(fixture);
    const fold = root.querySelector('.collapse-region.open') as HTMLElement;
    expect([...fold.querySelectorAll('.grant-row')].map((r) => text(r.querySelector('.grant-text')!))).toEqual([
      'Policy ci-read-internal: readit/npm-internal',
      'Inline grant 1: deploy, readit/npm-internal · some packages or paths',
    ]);
    expect(fold.querySelector('a.whole')!.getAttribute('href')).toContain('tab=repositories');
    await expectAccessible(root);
  });

  it('R-UI-279 R-CI-038 Disable at the row\'s end is the mapping\'s PUT with the ETag the row was read with, the labels as stored', async () => {
    const labels = { '4711': 'acme' };
    const { root, fixture, get } = await renderScreen(PipelineList, {
      setup: (g) => {
        twoMappings(g);
        ci(g).mappings[0] = { ...ci(g).mappings[0]!, labels };
      },
    });
    root.querySelector<HTMLButtonElement>('button[aria-label^="Actions for Every project"]')!.click();
    await settle(fixture);
    expect([...overlay().querySelectorAll('.menu-item')].map((i) => text(i))).toEqual(['Edit', 'Disable', 'Delete']);
    await answerOf(fixture, () => buttonByText(overlay(), 'Disable').click());
    expect(ci(get).calls).toContain('replaceMapping system gitlab-com/team-a-release');
    expect(ci(get).ifMatch).toEqual(['"1"']);
    expect(ci(get).mappings[0]!.enabled).toBe(false);
    // A save replaces the mapping: without the labels in its body it would clear them.
    expect(ci(get).mappings[0]!.labels).toEqual(labels);
    expect(text(root.querySelector('tbody > tr')!)).toContain('Disabled');
  });

  it('R-UI-279 a stale ETag answers 412 and the refusal stands above the list, which reads again', async () => {
    const { root, fixture, get } = await renderScreen(PipelineList, { setup: twoMappings });
    // Another administrator saved the mapping after the list was read.
    ci(get).mappings = ci(get).mappings.map((m) => (m.name === 'team-a-release' ? { ...m, version: 2 } : m));
    root.querySelector<HTMLButtonElement>('button[aria-label^="Actions for Every project"]')!.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay(), 'Disable').click());
    expect(root.querySelector('quader-error-notice')).toBeTruthy();
    expect(ci(get).mappings[0]!.enabled).toBe(true);
  });

  it('R-UI-279 an inline grant\'s actions change in a dialog, and a grant is removed after a question', async () => {
    const { root, fixture, get } = await renderScreen(PipelineList, { setup: twoMappings });
    root.querySelector<HTMLButtonElement>('th button[aria-expanded]')!.click();
    await settle(fixture);
    root.querySelector<HTMLButtonElement>('button[aria-label="Actions for Inline grant 1 of team-a-release"]')!.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay(), 'Change actions').click());
    const dialog = overlay().querySelector('quader-ci-inline-actions-dialog') as HTMLElement;
    expect(text(dialog)).toContain('Actions of inline grant 1');
    const deploy = [...dialog.querySelectorAll('label')].find((l) => text(l) === 'deploy')!.querySelector('input')!;
    deploy.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(dialog, 'Save actions').click());
    expect(ci(get).mappings[0]!.grants.inline![0]!.actions).toEqual(['read']);

    root.querySelector<HTMLButtonElement>('button[aria-label="Actions for Policy ci-read-internal of team-a-release"]')!.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay(), 'Remove grant').click());
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-confirm-dialog')!, 'Remove').click());
    expect(ci(get).mappings[0]!.grants.policies).toEqual([]);
  });

  it('R-UI-279 Edit opens the full editor as a dialog on the page, without the page\'s heading', async () => {
    const { root, fixture } = await renderScreen(PipelineList, { setup: twoMappings });
    root.querySelector<HTMLButtonElement>('button[aria-label^="Actions for Every project"]')!.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay(), 'Edit').click());
    const dialog = overlay().querySelector('quader-ci-mapping-editor-dialog') as HTMLElement;
    expect(text(dialog.querySelector('h2')!)).toBe('gitlab-com/team-a-release');
    expect(dialog.querySelector('quader-page-header')).toBeNull();
    expect(text(dialog)).toContain('Save mapping');
  });

  it('R-UI-021 the editor dialog asks before unsaved changes go, and closes at once without any', async () => {
    const { root, fixture } = await renderScreen(PipelineList, { setup: twoMappings });
    const openEditor = async (): Promise<HTMLElement> => {
      root.querySelector<HTMLButtonElement>('button[aria-label^="Actions for Every project"]')!.click();
      await settle(fixture);
      await answerOf(fixture, () => buttonByText(overlay(), 'Edit').click());
      return overlay().querySelector('quader-ci-mapping-editor-dialog') as HTMLElement;
    };
    const escape = async (): Promise<void> => {
      await answerOf(fixture, () => document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })));
    };
    // Unchanged: Escape closes at once, no question.
    await openEditor();
    await escape();
    expect(overlay().querySelector('quader-ci-mapping-editor-dialog')).toBeNull();
    expect(overlay().querySelector('quader-confirm-dialog')).toBeNull();
    // Changed: Escape and Close ask; Cancel keeps the dialog and the entry, Discard closes it.
    const dialog = await openEditor();
    const description = dialog.querySelector<HTMLInputElement>('input[name="description"]')!;
    description.value = 'changed in the dialog';
    description.dispatchEvent(new Event('input'));
    await settle(fixture);
    await escape();
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(ask)).toContain('Discard unsaved changes?');
    expect(text(ask)).toContain('If you close this dialog, they are lost.');
    await answerOf(fixture, () => buttonByText(ask, 'Cancel').click());
    expect(overlay().querySelector('quader-ci-mapping-editor-dialog')).toBeTruthy();
    expect(dialog.querySelector<HTMLInputElement>('input[name="description"]')!.value).toBe('changed in the dialog');
    await answerOf(fixture, () => buttonByText(dialog.querySelector('.dialog-actions')!, 'Close').click());
    await answerOf(fixture, () => buttonByText(overlay().querySelector('quader-confirm-dialog')!, 'Discard and close').click());
    expect(overlay().querySelector('quader-ci-mapping-editor-dialog')).toBeNull();
  });

  it('R-UI-279 a reader sees the rows without the edits; the filters reach the API', async () => {
    const { root, fixture, get } = await renderScreen(PipelineList, { setup: twoMappings, capabilities: ['ci:read'] });
    expect(root.querySelector('button[aria-label^="Actions for"]')).toBeNull();
    root.querySelector<HTMLButtonElement>('th button[aria-expanded]')!.click();
    await settle(fixture);
    expect(root.querySelector('.grant-row button')).toBeNull();
    fixture.componentRef.setInput('linked', { repository: 'web/docs' });
    await settle(fixture);
    expect(ci(get).viewFilters.at(-1)).toEqual({ issuer: undefined, project: undefined, repository: 'web/docs', writes: undefined, q: undefined });
    expect([...root.querySelectorAll('tbody > tr:not(.expansion)')]).toHaveLength(1);
    expect(text(root)).toContain('Repository: web/docs');
  });
});

describe('The every-job row of the CI view (R-UI-279, R-CI-039)', () => {
  it('R-CI-039 Disable on the every-job row is the PUT of its own route', async () => {
    const { root, fixture, get } = await renderScreen(PipelineList, {
      setup: (g) => {
        ci(g).mappings = [
          sampleMapping({
            name: 'every-job',
            tier: 'every-job',
            priority: 1,
            match: { everyJob: true },
            grants: { policies: [], groups: [], inline: [{ repositories: ['upstream/*'], packages: { include: ['*'] }, actions: ['read'] }] },
          }),
        ];
      },
    });
    root.querySelector<HTMLButtonElement>('td.actions button')!.click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(overlay(), 'Disable').click());
    expect(ci(get).calls).toContain('putEveryJob gitlab-com');
    expect(ci(get).calls.some((c) => c.startsWith('replaceMapping'))).toBe(false);
  });
});

describe('The CI view by repository (R-UI-279, R-CI-036)', () => {
  it('R-UI-279 each repository with its pipelines and what they may do; an internal one says every token of a private issuer reads it', async () => {
    const { root } = await renderScreen(RepositoryReachList, {
      setup: (g) => {
        twoMappings(g);
        ci(g).viewRepositoryRows = [
          {
            repository: 'web/docs', format: 'generic', class: 'local', visibility: 'internal', everyPrivateCiToken: true, actions: ['read'], pipelineCount: 12,
            pipelines: [{ key: 'gitlab-com|repository|project_id|4712||', issuer: 'gitlab-com', issuerKind: 'gitlab', pin: { kind: 'repository', claim: 'project_id', values: ['4712'] }, ref: [], name: 'acme/docs', mappings: ['web/web-docs-read'], actions: ['read'] }],
          },
        ];
      },
    });
    const row = root.querySelector('tbody tr') as HTMLElement;
    expect(text(row.querySelector('th')!)).toBe('web/docsgeneric · local');
    expect(text(row)).toContain('acme/docs');
    expect(text(row)).toContain('Every token of your own CI: read');
    const all = [...row.querySelectorAll('a')].find((a) => text(a).startsWith('All 12'))!;
    expect(all.getAttribute('href')).toContain('repository=web%2Fdocs');
    await expectAccessible(root);
  });

  it('R-UI-279 a pipeline\'s link filters the tab by it, named in its chip', async () => {
    const { root, fixture, get } = await renderScreen(RepositoryReachList, { setup: twoMappings });
    fixture.componentRef.setInput('linked', { pipeline: 'gitlab-com|system|team-a-release' });
    await settle(fixture);
    expect(ci(get).viewFilters.at(-1)?.pipeline).toBe('gitlab-com|system|team-a-release');
    expect(text(root)).toContain('Pipeline:');
    expect(pipelineKeyLabel('gitlab-com|repository|project_id|4711|main|')).toBe('gitlab-com · 4711 · main');
  });
});

describe('The CI view page (R-UI-279)', () => {
  it('R-UI-279 the tab comes from the address, the Pipelines tab first', async () => {
    const { root, fixture } = await renderScreen(CiView);
    expect(text(root.querySelector('[role="tab"][aria-selected="true"]')!)).toBe('Pipelines');
    expect(root.querySelector('quader-ci-pipeline-list')).toBeTruthy();
    fixture.componentRef.setInput('tab', 'issuers');
    await settle(fixture);
    expect(root.querySelector('quader-ci-issuer-list')).toBeTruthy();
    expect([...root.querySelectorAll('[role="tab"]')].map((t) => text(t))).toEqual(['Pipelines', 'Repositories', 'Issuers', 'Issuances', 'Provider connections']);
  });
});

describe('The words and edits of the CI view (R-CI-036)', () => {
  it('R-CI-036 names a pipeline by its path, its tenant or its condition, and counts its reach', () => {
    const pin = (kind: 'repository' | 'tenant' | 'none', values: string[]) => ({ kind, claim: kind === 'none' ? '' : 'project_id', values });
    expect(pipelineName({ issuerKind: 'github', pin: pin('tenant', ['88']), name: null, ref: [] })).toBe('Every repository of organization 88');
    expect(pipelineName({ issuerKind: 'gitlab', pin: pin('none', []), name: null, ref: [] })).toBe('Every job its condition matches');
    const every = { issuerKind: 'gitlab', pin: { kind: 'every-job' as const, claim: '', values: [] }, name: null, ref: [] };
    expect(pipelineName(every)).toBe('Every job');
    expect(pipelinePins(every)).toBe('and every internal repository');
    const web = { issuerKind: 'gitlab', pin: pin('repository', ['4711']), name: 'acme/web', ref: ['main'], environment: ['prod'] };
    expect(pipelineName(web)).toBe('acme/web');
    expect(pipelinePins(web)).toBe('ID 4711 · ref main · environment prod');
    const picked = { issuerKind: 'gitlab', pin: pin('tenant', ['88']), name: 'acme', ref: [] };
    expect(pipelineName(picked)).toBe('Every project of group acme');
    expect(pipelinePins(picked)).toBe('ID 88');
    expect(reachText(1, false)).toBe('1\u00a0repository');
    expect(reachText(0, true)).toBe('decided per job');
    expect(reachText(3, true)).toBe('3\u00a0repositories and more per job');
  });

  it('R-CI-036 an edit keeps the rest of the mapping; a project mapping names its policies bare', () => {
    const m = sampleMapping({ tier: 'project:web', project: 'web', grants: { policies: ['web-read'], groups: [], inline: [{ repositories: ['a', 'b'], actions: ['read'] }] } });
    expect(withoutSelector(m, 0, 'a').grants.inline).toEqual([{ repositories: ['b'], actions: ['read'] }]);
    const noPolicy = withoutGrant(m, { kind: 'policy', policy: 'web/web-read', group: null, ordinal: null, selectors: [], actions: ['read'], narrowed: false, templated: false, repositoryCount: 0, repositories: [] });
    expect(noPolicy.grants.policies).toEqual([]);
    expect('groups' in noPolicy.grants).toBe(false);
    expect(noPolicy.match).toEqual(m.match);
  });
});

