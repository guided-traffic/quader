import { PicturesApi } from '../../api/pictures-api';
import { ProjectsApi } from '../../api/projects-api';
import { RepositoriesApi } from '../../api/repositories-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { FakePicturesApi } from '../../api/testing/fakes-pictures';
import { FakeProjectsApi, sampleProject } from '../../api/testing/fakes-projects';
import { ProjectContext } from '../../core/project-context';
import { ProjectSettings } from '../../features/projects/project-settings';
import { RepositoryDetail } from '../../features/repositories/repository-detail';
import { answerOf, buttonByText, expectAccessible, renderScreen, saveButton, text, type } from '../../testing/screen';
import { PICTURE_TOOLS } from './picture-file';
import { fakeTools, pictureFile } from './testing';

const ICON = '/api/v1/avatars/a1';

interface Given {
  readonly project?: string;
  readonly role?: 'owner' | 'developer';
  readonly avatarUrl?: string | null;
}

/** Settings of a project or of its repository `generic-local`, for the administrator or for a member with one role. */
async function open(screen: typeof ProjectSettings | typeof RepositoryDetail, { project = 'web', role, avatarUrl = null }: Given = {}) {
  const r = await renderScreen<ProjectSettings | RepositoryDetail>(screen, {
    inputs: screen === ProjectSettings ? { project } : { project, key: 'generic-local' },
    providers: [{ provide: PICTURE_TOOLS, useValue: fakeTools({ width: 640, height: 480 }) }],
    setup: (get) => {
      (get(ProjectsApi) as FakeProjectsApi).projects = [sampleProject({ key: project, avatarUrl })];
      const repositories = get(RepositoriesApi) as FakeRepositoriesApi;
      repositories.repositories = repositories.repositories.map((repo) => (repo.key === 'generic-local' ? { ...repo, project, avatarUrl } : repo));
      if (role) (get(SessionApi) as FakeSessionApi).meResult = { roles: [], capabilities: [], projects: [{ key: project, role }] };
    },
  });
  const card = () => r.root.querySelector('quader-picture-card') as HTMLElement;
  return { ...r, card, api: r.get(PicturesApi) as FakePicturesApi };
}

describe('The card Icon in the settings of a project and of a repository (R-UI-051)', () => {
  // The card loads the dialog when it opens; loaded here, no test waits for the module.
  beforeAll(() => import('./picture-dialog'));

  it('R-UI-051 R-UI-102 an Owner sets the project\'s icon, and every mark of the project follows without a reload', async () => {
    const r = await open(ProjectSettings, { role: 'owner' });
    const context = r.get(ProjectContext);
    await context.ready();
    expect(r.card().querySelector('.quader-project-mark')?.getAttribute('data-letter')).toBe('W');
    await expectAccessible(r.root);
    const input = r.card().querySelector('input[type="file"]') as HTMLInputElement;
    Object.defineProperty(input, 'files', { configurable: true, value: { item: () => pictureFile(), length: 1 } });
    await answerOf(r.fixture, () => input.dispatchEvent(new Event('change')));
    const dialog = document.querySelector('quader-picture-dialog') as HTMLElement;
    expect(text(dialog)).toContain('Icon of Web platform');
    await answerOf(r.fixture, () => buttonByText(dialog, 'Save').click());
    expect(r.api.calls).toEqual(['set projects/web 1 0.5 0.5']);
    const shown = r.card().querySelector('.quader-project-mark img')?.getAttribute('src');
    expect(shown).toBe('/api/v1/projects/web/avatar/1');
    expect(context.pictureOf('web')).toBe(shown);
  });

  it('R-UI-051 R-UI-087 removing a repository\'s icon asks first and brings back the format\'s; a change typed beside it stays and saves', async () => {
    const r = await open(RepositoryDetail, { role: 'owner', avatarUrl: ICON });
    const head = () => r.root.querySelector('quader-page-header quader-own-picture img')?.getAttribute('src');
    expect(head()).toBe(ICON);
    await expectAccessible(r.root);
    const description = () => r.root.querySelector<HTMLTextAreaElement>('#f-description')!;
    type(description() as never, 'Typed before');
    await answerOf(r.fixture, () => buttonByText(r.card(), 'Remove icon').click());
    const confirm = document.querySelector('quader-confirm-dialog') as HTMLElement;
    expect(r.api.calls).toEqual([]);
    await answerOf(r.fixture, () => buttonByText(confirm, 'Remove icon').click());
    expect(r.api.calls).toEqual(['remove repositories/web/generic-local']);
    expect(head()).toBeUndefined();
    expect(r.card().querySelector('quader-own-picture quader-format-icon')).not.toBeNull();
    expect(description().value).toBe('Typed before');
    await answerOf(r.fixture, () => saveButton(r.root).click());
    expect((r.get(RepositoriesApi) as FakeRepositoriesApi).repositories.find((x) => x.key === 'generic-local')?.description).toBe('Typed before');
  });

  it('R-UI-051 R-AUTHZ-026 who may not change the settings sees the icon and no card', async () => {
    const project = await open(ProjectSettings, { role: 'developer', avatarUrl: ICON });
    expect(project.card()).toBeNull();
    const repository = await open(RepositoryDetail, { role: 'developer', avatarUrl: ICON });
    expect(repository.card()).toBeNull();
    expect(repository.root.querySelector('quader-page-header img')?.getAttribute('src')).toBe(ICON);
  });

  it('R-UI-051 R-AUTHZ-041 R-REPO-069 the project upstream and its repositories take no icon, not from an administrator either', async () => {
    expect((await open(ProjectSettings, { project: 'upstream' })).card()).toBeNull();
    expect((await open(RepositoryDetail, { project: 'upstream' })).card()).toBeNull();
    expect((await open(ProjectSettings)).card()).not.toBeNull();
  });
});
