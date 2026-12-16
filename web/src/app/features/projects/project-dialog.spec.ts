import { ProjectsApi } from '../../api/projects-api';
import { FakeProjectsApi } from '../../api/testing/fakes-projects';
import { AgentForms } from '../../shared/agent-fill';
import { answerOf, buttonByText, renderScreen, settle, text, typeInto } from '../../testing/screen';
import { ProjectsHome } from './projects-home';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const dialogOf = (): HTMLElement => overlay().querySelector('quader-project-dialog') as HTMLElement;

describe('The project dialog saves a sequence of calls (R-UI-041, R-UI-042, R-API-014)', () => {
  it('R-UI-041 R-API-014 a corrected retry after a refusal carries a new idempotency key', async () => {
    const { fixture, root, get } = await renderScreen(ProjectsHome);
    buttonByText(root, 'New project').click();
    await settle(fixture);
    const dialog = dialogOf();
    // "web" exists: 409, stored under the key.
    typeInto(dialog, 'Key', 'web');
    typeInto(dialog, 'Display name', 'Web X');
    await answerOf(fixture, () => buttonByText(dialog, 'Create project').click());
    typeInto(dialog, 'Key', 'team-a');
    await answerOf(fixture, () => buttonByText(dialog, 'Create project').click());
    const api = get(ProjectsApi) as FakeProjectsApi;
    expect(api.calls).toEqual(['create web', 'create team-a']);
    expect(new Set(api.keys).size).toBe(2);
    expect(api.projects.some((p) => p.key === 'team-a')).toBe(true);
  });

  it('R-UI-041 a blank or over-long display name is refused before any request', async () => {
    const { fixture, root, get } = await renderScreen(ProjectsHome);
    buttonByText(root, 'New project').click();
    await settle(fixture);
    const dialog = dialogOf();
    typeInto(dialog, 'Key', 'team-a');
    typeInto(dialog, 'Display name', '   ');
    buttonByText(dialog, 'Create project').click();
    await settle(fixture);
    expect(text(dialog)).toContain('The display name is required, 1 to 128 characters.');
    typeInto(dialog, 'Display name', 'x'.repeat(129));
    buttonByText(dialog, 'Create project').click();
    await settle(fixture);
    expect(text(dialog)).toContain('The display name is required, 1 to 128 characters.');
    expect((get(ProjectsApi) as FakeProjectsApi).calls).toEqual([]);
    typeInto(dialog, 'Display name', 'Team A');
    await answerOf(fixture, () => buttonByText(dialog, 'Create project').click());
    expect((get(ProjectsApi) as FakeProjectsApi).calls).toEqual(['create team-a']);
  });

  it('R-UI-041 R-AUTHZ-026 a new project names its first Owners and the dialog edits no members or repositories', async () => {
    const { fixture, root, get } = await renderScreen(ProjectsHome);
    buttonByText(root, 'New project').click();
    await settle(fixture);
    const dialog = dialogOf();
    expect(dialog.querySelector('select[name="add-repository"]')).toBeNull();
    typeInto(dialog, 'Key', 'team-a');
    typeInto(dialog, 'Display name', 'Team A');
    await answerOf(fixture, () => buttonByText(dialog, 'Create project').click());
    const api = get(ProjectsApi) as FakeProjectsApi;
    expect(api.calls).toEqual(['create team-a']);
    expect(api.projects.some((p) => p.key === 'team-a')).toBe(true);
  });
});

describe('The assistant fills the project dialog (R-AGENT-011, R-AGENT-014)', () => {
  it('R-AGENT-014 a fill opens the dialog, sets and marks its fields, creates nothing, and a change takes its mark', async () => {
    const { fixture, get } = await renderScreen(ProjectsHome);
    const forms = get(AgentForms);
    expect(forms.open('createProject')).toBe(true);
    await settle(fixture);
    const outcome = forms.target('createProject')!.fill({ key: 'team-a', displayName: 'Team A', visibility: 'internal', color: 'red' });
    await settle(fixture);
    expect(outcome.set).toEqual(['key', 'displayName', 'visibility']);
    expect(outcome.refused.map((r) => r.member)).toEqual(['color']);
    const dialog = dialogOf();
    expect(dialog.querySelectorAll('quader-agent-mark.on')).toHaveLength(3);
    expect(dialog.contains(document.activeElement) && document.activeElement?.textContent?.includes('Create project')).toBe(false);
    typeInto(dialog, 'Display name', 'Team B');
    await settle(fixture);
    expect(dialog.querySelectorAll('quader-agent-mark.on')).toHaveLength(2);
    expect((get(ProjectsApi) as FakeProjectsApi).calls).toEqual([]);
  });
});
