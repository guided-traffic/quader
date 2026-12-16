import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi, GENERIC_FORMAT, NUGET_FORMAT, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle, text, type } from '../../testing/screen';
import { RepositoryCreate } from './repository-create';

async function openForm(format: string) {
  return renderScreen(RepositoryCreate, {
    inputs: { project: 'web', format },
    setup: (get) => {
      (get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [GENERIC_FORMAT, PACKAGE_FORMAT, NUGET_FORMAT];
    },
  });
}

describe("The creation form of a repository takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-014 a fill sets the class first and marks each field it set; a change of the key takes its mark only', async () => {
    const r = await openForm('nuget');
    const target = TestBed.inject(AgentForms).target('createProjectRepository')!;
    const outcome = target.fill({
      key: 'nuget-cache',
      description: 'The packages of nuget.org, cached.',
      remote: { url: 'https://api.nuget.org/v3/index.json', password: { value: 'never' } },
      class: 'remote',
      format: 'nuget',
      adminNotes: 'Asked for by the web team.',
      unknownMember: 1,
    });
    await settle(r.fixture);
    expect(outcome.set).toEqual(['class', 'key', 'description', 'remote.url', 'adminNotes']);
    expect(outcome.refused.map((x) => x.member)).toEqual(['remote', 'unknownMember']);
    expect(r.root.querySelector<HTMLInputElement>('#f-key')!.value).toBe('nuget-cache');
    expect(r.root.querySelector<HTMLInputElement>('input[name="class"][value="remote"]')!.checked).toBe(true);
    const marked = () => [...r.root.querySelectorAll('quader-agent-mark.on')].map((m) => text(m));
    expect(marked()).toHaveLength(5);
    expect(marked()).toContain('auto_awesomeFilled by the assistant: Upstream URL');
    // Advanced settings opened, so the notes the assistant set are seen.
    expect(r.root.querySelector('quader-disclosure.advanced-settings [aria-expanded]')?.getAttribute('aria-expanded')).toBe('true');
    // Nothing was submitted, and the focus did not move to the form's button.
    expect((r.get(RepositoriesApi) as FakeRepositoriesApi).repositories.some((x) => x.key === 'nuget-cache')).toBe(false);
    expect(document.activeElement?.textContent?.trim()).not.toBe('Create repository');

    type(r.root.querySelector<HTMLInputElement>('#f-key')!, 'nuget-org');
    await settle(r.fixture);
    expect(marked()).toHaveLength(4);
    expect(r.root.querySelector('#f-key')?.closest('.field')?.querySelector('quader-agent-mark.on')).toBeNull();
    expect(r.root.querySelector('#f-description')?.closest('.field')?.querySelector('quader-agent-mark.on')).not.toBeNull();
  });

  it('R-AGENT-011 the form of another format, or a class the format lacks, is refused with the reason; the view names the form', async () => {
    const r = await openForm('nuget');
    const forms = TestBed.inject(AgentForms);
    const outcome = forms.target('createProjectRepository')!.fill({ format: 'npm', class: 'nowhere' });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused[0]?.reason).toContain('no class nowhere');
    expect(outcome.refused[1]?.reason).toContain('open the form of npm');
    expect(forms.current()?.values()).toMatchObject({ class: 'local', format: 'nuget' });
    r.fixture.destroy();
    expect(forms.current()).toBeNull();
  });
});
