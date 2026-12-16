import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { CiApi } from '../../api/ci-api';
import { FakeCiApi } from '../../api/testing/fakes-ci';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle, text } from '../../testing/screen';
import { DelegationForm } from './delegation-form';
import { IssuerCreate, IssuerDetail } from './issuer-detail';
import { MappingEditor } from './mapping-editor';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const marked = (root: HTMLElement): string[] => [...root.querySelectorAll('quader-agent-mark.on')].map((m) => text(m));

describe("The forms of CI take the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-014 a new issuer takes the CI system first, opens More settings for a field behind it, and saves nothing', async () => {
    const r = await renderScreen(IssuerCreate);
    const target = TestBed.inject(AgentForms).target('createCiIssuer')!;
    const outcome = target.fill({
      name: 'octo',
      kind: 'github',
      allowedAudiences: ['https://quader.example.com'],
      clockSkewSeconds: 30,
      recipe: 'circleci',
      source: 'api',
    });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['kind', 'name', 'allowedAudiences', 'clockSkewSeconds']);
    expect(outcome.refused.map((x) => [x.member, x.reason])).toEqual([
      ['recipe', 'recipe takes no value unless the kind is generic.'],
      ['source', 'The issuer has no field for source.'],
    ]);
    expect(r.root.querySelector<HTMLInputElement>('input[name="name"]')!.value).toBe('octo');
    expect(r.root.querySelector('[data-testid="ci-kind-github"]')!.getAttribute('aria-pressed')).toBe('true');
    // The field behind More settings is shown, and the one line at its top names it by its label.
    expect(marked(r.root)).toContain('auto_awesomeFilled by the assistant: Clock skew (seconds)');
    expect(target.values()).toMatchObject({ name: 'octo', kind: 'github', clockSkewSeconds: 30 });
    expect(ci(r.get).issuers.some((i) => i.name === 'octo')).toBe(false);
  });

  it('R-AGENT-011 an issuer of the Helm configuration is read-only: every member is refused with the reason', async () => {
    await renderScreen(IssuerDetail, { inputs: { issuer: 'corp-gitlab', tab: 'settings' } });
    const outcome = TestBed.inject(AgentForms).target('replaceCiIssuer')!.fill({ description: 'x', name: 'other' });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused.map((x) => x.reason)).toEqual([expect.stringContaining('read-only'), expect.stringContaining('read-only')]);
  });

  it('R-AGENT-014 a new delegation takes its delegate by reference, its lists one entry per line and its actions', async () => {
    const r = await renderScreen(DelegationForm, { inputs: { issuer: 'gitlab-com' } });
    await settle(r.fixture);
    const outcome = TestBed.inject(AgentForms).target('createCiDelegation')!.fill({
      delegate: 'team-a',
      allowedRepositoryIds: ['4242', '4343'],
      allowedRepositories: ['web/npm-team-*'],
      allowedActions: ['deploy', 'read', 'manage'],
      maxTtlSeconds: 600,
    });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['allowedRepositoryIds', 'allowedRepositories', 'maxTtlSeconds']);
    expect(outcome.refused.map((x) => x.member)).toEqual(['delegate', 'allowedActions']);
    expect(outcome.refused[0]!.reason).toBe('delegate takes user:<name> or group:<name>.');
    expect(r.root.querySelector<HTMLTextAreaElement>('textarea[name="repositoryIds"]')!.value).toBe('4242\n4343');
    expect(r.root.querySelector<HTMLInputElement>('input[name="maxTtlSeconds"]')!.value).toBe('600');
    expect(marked(r.root)).toHaveLength(3);
    expect(ci(r.get).delegations).toEqual([]);
  });

  it('R-AGENT-014 a stored mapping takes its condition into the builder and its grants into their rows; its name is fixed', async () => {
    const r = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    await settle(r.fixture);
    const target = TestBed.inject(AgentForms).target('replaceCiMapping')!;
    const outcome = target.fill({
      name: 'renamed',
      match: { all: [{ claim: 'project_id', equals: '42' }, { claim: 'ref_protected', equals: true }] },
      grants: { policies: [], inline: [{ repositories: ['npm-internal'], packages: { include: ['**'] }, actions: ['read'] }] },
      options: { allowUnprotectedRefs: 'yes' },
    });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['match', 'grants']);
    expect(outcome.refused.map((x) => [x.member, x.reason])).toEqual([
      ['name', 'The name of a stored mapping is fixed.'],
      ['options', 'options takes an object of allowUnprotectedRefs (true or false).'],
    ]);
    const claims = [...r.root.querySelectorAll<HTMLInputElement>('quader-ci-condition-node input[list="ci-claims"]')].map((i) => i.value);
    expect(claims).toEqual(['project_id', 'ref_protected']);
    expect(target.values()).toMatchObject({ grants: { policies: [], inline: [{ repositories: ['npm-internal'], actions: ['read'] }] } });
    expect(marked(r.root)).toHaveLength(2);
    expect(ci(r.get).calls.some((c) => c.startsWith('replaceMapping'))).toBe(false);
  });

  it('R-AGENT-014 what every job reads opens its editor and takes the repositories and policies of the grants, nothing else', async () => {
    const r = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com', tab: 'mappings' } });
    await settle(r.fixture);
    const target = TestBed.inject(AgentForms).target('putCiEveryJob')!;
    const refused = target.fill({ grants: { groups: ['ci-readers'] } });
    expect(refused.refused[0]!.reason).toContain('grants takes an object of inline');
    const outcome = target.fill({ grants: { inline: [{ repositories: ['upstream/*', 'mirrors/*'], actions: ['read'] }], policies: [] }, priority: 1 });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['grants']);
    expect(outcome.refused.map((x) => x.member)).toEqual(['priority']);
    expect(r.root.querySelector<HTMLTextAreaElement>('textarea[name="every-job-repositories"]')!.value).toBe('upstream/*\nmirrors/*');
    expect(marked(r.root)).toHaveLength(1);
  });
});
