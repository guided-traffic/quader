import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { CleanupApi } from '../../api/cleanup-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakeCleanupApi } from '../../api/testing/fakes-cleanup';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle } from '../../testing/screen';
import { CleanupRuleEditor } from './cleanup-rule-editor';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;

function withRepository(get: Get, key: string, format: string): void {
  (get(RepositoriesApi) as FakeRepositoriesApi).repositories.push({ key, project: 'web', class: 'local', format, disabled: false });
}

describe("The cleanup rule editor takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-011 a new rule of a repository takes its key and conditions through its draft, opens the advanced settings for a pattern and saves nothing', async () => {
    const { fixture, root, get } = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'npm-internal' }, setup: (g) => withRepository(g, 'npm-internal', 'npm') });
    await settle(fixture);
    const outcome = TestBed.inject(AgentForms).target('createRepositoryCleanupRule')!.fill({
      key: 'old-builds',
      spec: { conditions: { olderThanDays: 90, notInCurrentMajor: true }, packages: { include: ['@web/*'] } },
      enabled: false,
    });
    await settle(fixture);
    expect(outcome.set).toEqual(expect.arrayContaining(['key', 'spec.conditions.olderThanDays', 'spec.conditions.notInCurrentMajor', 'spec.packages.include']));
    expect(outcome.refused).toEqual([{ member: 'enabled', reason: 'A rule is switched by Disable or Enable on its page; the editor saves it enabled.' }]);
    expect(root.querySelector<HTMLInputElement>('input[name="key"]')!.value).toBe('old-builds');
    expect(root.querySelector<HTMLTextAreaElement>('[name="packages-include"] textarea, textarea[name="packages-include"]')!.value).toBe('@web/*');
    expect(root.querySelectorAll('quader-agent-mark.on').length).toBeGreaterThan(0);
    expect((get(CleanupApi) as FakeCleanupApi).calls.filter((c) => c.op === 'create')).toEqual([]);
  });

  it('R-AGENT-011 a condition the format lacks is refused with the value the form holds instead', async () => {
    const { fixture } = await renderScreen(CleanupRuleEditor, { inputs: { project: 'web', key: 'debian' }, setup: (g) => withRepository(g, 'debian', 'deb') });
    await settle(fixture);
    const outcome = TestBed.inject(AgentForms).target('createRepositoryCleanupRule')!.fill({ spec: { conditions: { prereleasesOnly: true, olderThanDays: 30 } } });
    expect(outcome.set).toEqual(['spec.conditions.olderThanDays']);
    expect(outcome.refused.map((r) => r.member)).toEqual(['spec.conditions.prereleasesOnly']);
  });
});
