import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, saveButton, settle } from '../../testing/screen';
import { RepositoryDetail } from './repository-detail';

describe("The settings page of a repository takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-014 a fill sets the members of the page draft in their sections, opens them, refuses another section\'s; a save clears its own marks', async () => {
    const r = await renderScreen(RepositoryDetail, { inputs: { project: 'web', key: 'generic-local' } });
    const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
    const outcome = TestBed.inject(AgentForms).target('updateRepository')!.fill({
      description: 'Installers of the web team',
      adminNotes: 'Asked for by the web team.',
      includePatterns: ['tools/**'],
      visibility: { artifacts: 'public' },
      remote: { url: 'https://example.org' },
    });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['description', 'adminNotes', 'includePatterns']);
    expect(outcome.refused.map((x) => x.member)).toEqual(['visibility', 'remote']);
    expect(outcome.refused[0]?.reason).toContain('section Visibility');
    expect(r.root.querySelector<HTMLTextAreaElement>('#f-description')!.value).toBe('Installers of the web team');
    const marked = () => r.root.querySelectorAll('quader-agent-mark.on').length;
    expect(marked()).toBe(3);
    // Nothing was saved by the fill.
    expect(fake.patches).toEqual([]);

    saveButton(r.root, 'General').click();
    await settle(r.fixture);
    expect(fake.patches.map((p) => Object.keys(p.patch))).toEqual([['description']]);
    expect(r.root.querySelector('#f-description')?.closest('.field')?.querySelector('quader-agent-mark.on')).toBeNull();
    expect(marked()).toBe(2);
  });
});
