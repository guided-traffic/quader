import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { vi } from 'vitest';
import { ApiError } from '../../api/problem';
import { FormatDescriptor, RepositoriesApi, Repository } from '../../api/repositories-api';
import {
  CLAMAV_DEFINITIONS_FORMAT,
  CONDA_FORMAT,
  DEB_FORMAT,
  FakeRepositoriesApi,
  GENERIC_FORMAT,
  GO_FORMAT,
  HELM_FORMAT,
  NUGET_FORMAT,
  OCI_FORMAT,
  PACKAGE_FORMAT,
  PYPI_FORMAT,
  RPM_FORMAT,
  sampleRepositoryDefaults,
} from '../../api/testing/fakes-catalog';
import { ConnectionTestStage } from '../../api/connection-test';
import { testStage } from '../../api/testing/fakes-agent-settings';
import { EXPIRED_KEYS, RPM_OFFERED_KEY, rpmUpstreamTest, upstreamTestFailed, upstreamTestPassed } from '../../api/testing/fakes-upstream-test';
import { button, expectAccessible, renderScreen, settle, steppedClock, storedText, text, type } from '../../testing/screen';
import { DraftStore } from '../../shared/drafts';
import { classTrustHint } from './repository-class';
import { RepositoryCreate, newRepositoryTitle } from './repository-create';
import { ActivatedRouteSnapshot, convertToParamMap } from '@angular/router';

const NO_VIRTUAL: FormatDescriptor = { ...NUGET_FORMAT, classes: ['local', 'remote'] };
/** A format with a remote class and no presets: its URL is typed. */
const NO_PRESETS: FormatDescriptor = { ...NUGET_FORMAT, upstreamPresets: [] };

/** The pause after the last key before a typed key's availability is asked (`scheduleKeyCheck` of repository-create.ts). */
const KEY_PAUSE_MS = 400;

type Form = Awaited<ReturnType<typeof renderScreen<RepositoryCreate>>>;

async function openForm(
  format: string,
  options: {
    formats?: readonly FormatDescriptor[];
    setup?: (fake: FakeRepositoriesApi) => void;
    capabilities?: readonly string[];
  } = {},
): Promise<Form & { fake: FakeRepositoriesApi }> {
  const r = await renderScreen(RepositoryCreate, {
    inputs: { project: 'web', format },
    ...(options.capabilities ? { capabilities: options.capabilities } : {}),
    setup: (get) => {
      const fake = get(RepositoriesApi) as FakeRepositoriesApi;
      fake.formatsResult = options.formats ?? [GENERIC_FORMAT, PACKAGE_FORMAT, NUGET_FORMAT, OCI_FORMAT, DEB_FORMAT];
      options.setup?.(fake);
    },
  });
  return { ...r, fake: r.get(RepositoriesApi) as FakeRepositoriesApi };
}

const $ = <T extends Element = HTMLInputElement>(r: Form, selector: string) => r.root.querySelector<T & Element>(selector)!;

async function chooseClass(r: Form, cls: string) {
  $(r, `input[name="class"][value="${cls}"]`).click();
  await settle(r.fixture);
}

async function openAdvanced(r: Form) {
  button(r.root, /Advanced settings/).click();
  await settle(r.fixture);
}

async function create(r: Form) {
  button(r.root, 'Create repository').click();
  await settle(r.fixture);
}

function stayOnPage(): ReturnType<typeof vi.spyOn> {
  return vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
}

const created = (fake: FakeRepositoriesApi, key: string) => fake.repositories.find((x) => x.key === key) as Repository;

describe('The creation form of a repository', () => {
  it('R-UI-080 R-UI-088 is one page titled after the format, with Change format, no step list and no Next button', async () => {
    const r = await openForm('nuget');
    expect(text($(r, 'h1'))).toBe('New NuGet repository');
    expect(r.root.querySelector('nav ol, [aria-current="step"]')).toBeNull();
    expect([...r.root.querySelectorAll('button')].some((b) => /^\s*Next\s*$/.test(b.textContent ?? ''))).toBe(false);
    const change = [...r.root.querySelectorAll('a')].find((a) => text(a) === 'Change format')!;
    expect(change.getAttribute('href')).toBe('/projects/web/repositories/new?kind=one');
    const oci = await openForm('oci');
    expect(text($(oci, 'h1'))).toBe('New OCI (Docker) repository');
    for (const h of oci.root.querySelectorAll('h1, h2, h3')) expect(text(h), text(h)).not.toMatch(/ and /);
    await expectAccessible(oci.root);
  });

  it('R-UI-080 the class is a radio group preset to local; a class the format lacks is disabled with its reason', async () => {
    const r = await openForm('nuget', { formats: [NO_VIRTUAL] });
    const radio = (c: string) => $(r, `input[name="class"][value="${c}"]`);
    expect(radio('local').checked).toBe(true);
    expect(radio('virtual').disabled).toBe(true);
    expect(text(r.root.querySelector('fieldset.choices')!)).toContain('NuGet does not implement the class Virtual.');
    await expectAccessible(r.root);
  });

  it('R-DEB-029 a Debian repository warns at Remote and at Virtual whom the clients trust and what each lists; Local and other formats do not', async () => {
    const r = await openForm('deb');
    const remote = $<HTMLElement>(r, '[data-testid="class-hint-remote"]');
    const virtual = $<HTMLElement>(r, '[data-testid="class-hint-virtual"]');
    expect(r.root.querySelector('[data-testid="class-hint-local"]')).toBeNull();
    expect(remote.classList).toContain('warn');
    expect(text(remote)).toBe('warning');
    // Each sign is a focusable image named by its own sentence, which its tooltip shows; it stands outside the labels, so a tap pins the
    // tooltip and chooses no class.
    expect(remote.getAttribute('aria-label')).toBe(
      "Clients keep trusting the archive's own keys and see what it lists now; versions the archive dropped are not listed.",
    );
    expect(virtual.getAttribute('aria-label')).toBe("Clients add this repository's key, and it also lists versions the archive dropped.");
    expect(remote.closest('label')).toBeNull();
    remote.click();
    await settle(r.fixture);
    expect($(r, 'input[name="class"][value="local"]').checked).toBe(true);
    // The radio is named by its class and its sentence, not by the warning.
    expect(text($(r, 'label[for="class-remote"].choice-title'))).toBe('Remote');
    await expectAccessible(r.root);
    const nuget = await openForm('nuget');
    expect(nuget.root.querySelector('.class-hint')).toBeNull();
  });

  it('R-APK-015 R-APK-018 an apk repository warns at Remote that its clients keep their image\'s keys and at Virtual that they add its key', () => {
    expect(classTrustHint('apk', 'remote')).toContain('keys of Alpine or OpenWrt their image already holds');
    expect(classTrustHint('apk', 'virtual')).toContain("Clients add this repository's key");
    expect(classTrustHint('apk', 'local')).toBeNull();
  });

  it('R-UI-080 an unknown format of the address shows the chooser with the notice', async () => {
    const r = await openForm('rpm');
    expect(text($(r, 'h1'))).toBe('New repository');
    expect(text(r.root)).toContain('This installation has no format rpm.');
    expect(r.root.querySelectorAll('a.tile').length).toBe(5);
  });

  it('R-UI-080 R-CLAMAV-001 a system-only format at the address offers no form: one sentence, a link to its repository, the chooser', async () => {
    const formats = [GENERIC_FORMAT, NUGET_FORMAT, CLAMAV_DEFINITIONS_FORMAT];
    const r = await openForm('clamav', {
      formats,
      setup: (fake) => fake.repositories.push({ key: 'clamav', project: 'upstream', class: 'local', format: 'clamav' }),
    });
    expect(text($(r, 'h1'))).toBe('New repository');
    expect(text($(r, '[role="note"] > span:last-child'))).toBe(
      'This installation creates the repository of ClamAV definitions itself; it is not created here. It is upstream/clamav.',
    );
    expect($<HTMLAnchorElement>(r, '[role="note"] a').getAttribute('href')).toBe('/projects/upstream/repositories/clamav');
    expect(r.root.querySelector('form, input[name="class"], #f-key')).toBeNull();
    // The chooser asks first, the set chosen (R-UI-023).
    expect([...r.root.querySelectorAll('a.tile')].map((t) => t.getAttribute('href'))).toEqual([
      '/projects/web/repositories/new/generic/set',
      '/projects/web/repositories/new/nuget/set',
    ]);
    expect(r.fake.listFilters.at(-1)?.format).toBe('clamav');
    await expectAccessible(r.root);

    // A reader who sees no repository of the format gets the sentence without the link.
    const unseen = await openForm('clamav', { formats });
    expect(text($(unseen, '[role="note"] > span:last-child'))).toBe('This installation creates the repository of ClamAV definitions itself; it is not created here.');
    expect(unseen.root.querySelector('[role="note"] a')).toBeNull();

    // The title of the address is the chooser's.
    (TestBed.inject(RepositoriesApi) as FakeRepositoriesApi).formatsResult = formats;
    const route = { paramMap: convertToParamMap({ format: 'clamav' }) } as ActivatedRouteSnapshot;
    expect(await TestBed.runInInjectionContext(() => newRepositoryTitle(route, {} as never))).toBe('New repository');
  });

  it('R-UI-081 R-UI-084 R-UI-086 the key starts with the free suggestion and the opened form shows no error', async () => {
    const r = await openForm('npm', {
      setup: (fake) => fake.repositories.push({ key: 'npm-local', project: 'web', class: 'local', format: 'npm' }),
    });
    expect($(r, '#f-key').value).toBe('npm-local-2');
    expect(r.root.querySelector('.field-error, [aria-invalid="true"], [role="alert"]')).toBeNull();
    await chooseClass(r, 'remote');
    expect($(r, '#f-key').value).toBe('npm-remote');
    expect(r.root.querySelector('.field-error, [aria-invalid="true"]')).toBeNull();
  });

  it('R-UI-086 the key shows its error after it was left with a value, and an empty key stops a create with the summary', async () => {
    const r = await openForm('npm');
    const key = $(r, '#f-key');
    type(key, 'A');
    await settle(r.fixture);
    expect(r.root.querySelector('#e-key')).toBeNull();
    key.dispatchEvent(new Event('blur'));
    await settle(r.fixture);
    expect(text($(r, '#e-key'))).toBe('Use 2 to 64 lower-case letters and digits, with ., _, __ or - between them.');
    expect(key.getAttribute('aria-invalid')).toBe('true');

    type(key, '');
    await settle(r.fixture);
    await create(r);
    expect(r.fake.createKeys).toEqual([]);
    const summary = $(r, '[role="alert"]');
    expect(text(summary)).toContain('Key');
    await settle(r.fixture);
    expect(document.activeElement).toBe(summary);
    await expectAccessible(r.root);
  });

  it('R-UI-086 the availability of a typed key is asked after a pause and a taken key is named', async () => {
    const r = await openForm('generic', {
      setup: (fake) => fake.repositories.push({ key: 'taken', project: 'web', class: 'local', format: 'generic' }),
    });
    // The pause is what is tested, on the test's clock: within it nothing is asked, at its end the key is.
    const step = steppedClock(r.fixture);
    type($(r, '#f-key'), 'taken');
    await step(KEY_PAUSE_MS - 1);
    expect(r.root.querySelector('#e-key')).toBeNull();
    await step(1);
    expect(text($(r, '#e-key'))).toBe('A repository with this key already exists in the project.');
  });

  it("R-UI-086 an untouched key is never asked, also while the next class's suggestion is slow to come", async () => {
    const r = await openForm('npm');
    const asked = vi.spyOn(r.fake, 'get');
    let release!: () => void;
    r.fake.defaultsHold = new Promise((go) => (release = go));
    const step = steppedClock(r.fixture);
    // Not chooseClass nor a step: their settle waits for the held answer. The key's pause passes on the test's clock while it is held.
    $(r, 'input[name="class"][value="remote"]').click();
    r.fixture.detectChanges();
    await vi.advanceTimersByTimeAsync(KEY_PAUSE_MS);
    r.fixture.detectChanges();
    expect(asked).not.toHaveBeenCalled();
    r.fake.defaultsHold = null;
    release();
    await step(0);
    expect($(r, '#f-key').value).toBe('npm-remote');
    await step(KEY_PAUSE_MS);
    expect(asked).not.toHaveBeenCalled();
  });

  it('R-UI-081 R-UI-042 a create of a local generic repository without typing sends the identity only, once on a double click', async () => {
    const r = await openForm('generic');
    const navigate = stayOnPage();
    button(r.root, 'Create repository').click();
    button(r.root, 'Create repository').click();
    await settle(r.fixture);
    expect(r.fake.createKeys.length).toBe(1);
    expect(created(r.fake, 'generic-local-2')).toEqual({ key: 'generic-local-2', class: 'local', format: 'generic', project: 'web' });
    expect(navigate).toHaveBeenCalledWith(['/projects', 'web', 'repositories', 'generic-local-2']);
  });

  it('R-UI-081 R-UI-083 the main form holds no notes, patterns or switches; Advanced settings is closed and holds them, without Disabled', async () => {
    const r = await openForm('npm');
    const advanced = $(r, '.advanced-settings');
    const outside = [...r.root.querySelectorAll('form > *')].filter((el) => el !== advanced);
    for (const id of ['f-adminNotes', 'f-includePatterns', 'f-hideExistence', 'f-disabled']) {
      expect(outside.some((el) => el.querySelector(`#${id}`)), id).toBe(false);
    }
    expect(button(r.root, /Advanced settings/).getAttribute('aria-expanded')).toBe('false');
    expect(text(advanced)).toContain('Notes, paths and the settings of the format. The defaults suit most repositories.');
    await openAdvanced(r);
    expect([...advanced.querySelectorAll('h3')].map((h) => text(h))).toEqual([
      'Administrator notes',
      'Paths',
      'Access details',
      'npm settings',
    ]);
    expect(advanced.querySelector('#f-npm-latestGuard')).not.toBeNull();
    expect(r.root.querySelector('#f-disabled')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-UI-084 a format setting changed in Advanced settings is written; untouched ones are not', async () => {
    const r = await openForm('npm');
    stayOnPage();
    await openAdvanced(r);
    const guard = $(r, '#f-npm-latestGuard');
    expect(guard.checked).toBe(true);
    guard.click();
    type($(r, '#f-description'), 'Our packages');
    await settle(r.fixture);
    await create(r);
    expect(created(r.fake, 'npm-local')).toEqual({
      key: 'npm-local',
      class: 'local',
      format: 'npm',
      project: 'web',
      description: 'Our packages',
      npm: { latestGuard: false },
    });
  });

  it('R-UI-084 a local Debian repository shows the schema defaults as values and a create that keeps them writes none', async () => {
    const r = await openForm('deb');
    stayOnPage();
    await openAdvanced(r);
    expect($(r, '#f-deb-origin').value).toBe('quader');
    expect($<HTMLTextAreaElement>(r, '#f-deb-architectures').value).toBe('amd64\narm64');
    expect(text(r.root)).not.toContain('Default:');
    const origin = $(r, '#f-deb-origin');
    type(origin, '');
    await settle(r.fixture);
    origin.dispatchEvent(new Event('blur'));
    await settle(r.fixture);
    expect(origin.value).toBe('quader');
    await create(r);
    expect(created(r.fake, 'deb-local').deb).toBeUndefined();
  });

  it('R-UI-083 R-UI-044 a server error at /includePatterns/0 opens Advanced settings, marks the field, and the summary link focuses it', async () => {
    const r = await openForm('generic', {
      setup: (fake) => {
        fake.create = async () => {
          throw new ApiError(
            422,
            { code: 'validation_failed', errors: [{ pointer: '/includePatterns/0', code: 'invalid_value', reason: 'pattern', detail: 'bad pattern' }] },
            null,
          );
        };
      },
    });
    await create(r);
    expect(button(r.root, /Advanced settings/).getAttribute('aria-expanded')).toBe('true');
    expect($(r, '#f-includePatterns').getAttribute('aria-invalid')).toBe('true');
    const link = r.root.querySelector<HTMLButtonElement>('[role="alert"] button')!;
    expect(text(link)).toBe('Include patterns');
    button(r.root, /Advanced settings/).click();
    await settle(r.fixture);
    link.click();
    await settle(r.fixture);
    expect(button(r.root, /Advanced settings/).getAttribute('aria-expanded')).toBe('true');
    expect(document.activeElement).toBe($(r, '#f-includePatterns'));
  });

  it('R-UI-082 an OCI remote offers the four registries; the pressed one follows the URL and the create sends the URL of another', async () => {
    const r = await openForm('oci');
    stayOnPage();
    await chooseClass(r, 'remote');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => text(b))).toEqual(['Docker Hub', 'Quay', 'GitHub (ghcr.io)', 'GitLab']);
    expect(presets.map((b) => b.getAttribute('aria-pressed'))).toEqual(['true', 'false', 'false', 'false']);
    expect($(r, '#f-remote-url').value).toBe('https://registry-1.docker.io/');
    expect($(r, '#f-remote-url').classList.contains('field-w-full')).toBe(true);

    presets[3]!.click();
    await settle(r.fixture);
    expect($(r, '#f-remote-url').value).toBe('https://registry.gitlab.com/');
    expect(presets.map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'false', 'false', 'true']);
    type($<HTMLSelectElement>(r, '#f-remote-authMode'), 'basic');
    await settle(r.fixture);
    expect(text($(r, '#d-remote-credential-hosts'))).toBe('The credential is sent to registry.gitlab.com and gitlab.com.');

    type($(r, '#f-remote-url'), 'https://registry.example.com/');
    await settle(r.fixture);
    expect(presets.every((b) => b.getAttribute('aria-pressed') === 'false')).toBe(true);
    presets[3]!.click();
    type($<HTMLSelectElement>(r, '#f-remote-authMode'), 'none');
    await settle(r.fixture);
    await create(r);
    expect(created(r.fake, 'oci-remote').remote).toEqual({ url: 'https://registry.gitlab.com/' });
    await expectAccessible(r.root);
  });

  it('R-UI-082 an npm remote has one pressed button, and a create that changes nothing sends no remote member', async () => {
    const r = await openForm('npm');
    stayOnPage();
    await chooseClass(r, 'remote');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([['npm public registry', 'true']]);
    await create(r);
    expect(created(r.fake, 'npm-remote').remote).toBeUndefined();
  });

  it('R-PYPI-021 a PyPI repository is titled after its format, and its remote offers PyPI in the field from the format list', async () => {
    const r = await openForm('pypi', { formats: [GENERIC_FORMAT, PYPI_FORMAT] });
    stayOnPage();
    expect(text($(r, 'h1'))).toBe('New PyPI repository');
    await chooseClass(r, 'remote');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([['PyPI', 'true']]);
    expect($(r, '#f-remote-url').value).toBe('https://pypi.org/simple/');
    await expectAccessible(r.root);
  });

  it('R-CONDA-022 a Conda remote offers conda-forge in the field and its channels as one-click choices; a subdir as the key is refused before it is sent', async () => {
    const r = await openForm('conda', { formats: [GENERIC_FORMAT, CONDA_FORMAT] });
    stayOnPage();
    expect(text($(r, 'h1'))).toBe('New Conda repository');
    await chooseClass(r, 'remote');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([
      ['conda-forge', 'true'],
      ['bioconda', 'false'],
      ['Anaconda main', 'false'],
    ]);
    expect($(r, '#f-remote-url').value).toBe('https://conda.anaconda.org/conda-forge/');
    // The refusal stands under the field as the key is typed, with the format's reason, and stops the create (Q-API-612).
    const key = $(r, '#f-key');
    type(key, 'linux-64');
    await settle(r.fixture);
    expect(text($(r, '#e-key'))).toContain("a Conda repository's key is none of conda's subdirs");
    expect(key.getAttribute('aria-invalid')).toBe('true');
    await create(r);
    expect(r.fake.createKeys).toEqual([]);
    expect(text($(r, '[role="alert"]'))).toContain('Key');
    type(key, 'linux-64-mirror');
    await settle(r.fixture);
    expect(r.root.querySelector('#e-key')).toBeNull();
    await expectAccessible(r.root);
  });

  it('R-HELM-021 a Helm repository is titled after its format, points to OCI for oci:// charts, and offers Prometheus Community', async () => {
    const r = await openForm('helm', { formats: [GENERIC_FORMAT, OCI_FORMAT, HELM_FORMAT] });
    stayOnPage();
    expect(text($(r, 'h1'))).toBe('New Helm repository');
    // One line under the title (Q-UI-2031), its link to New OCI repository in the same project.
    const pointer = $(r, '.oci-pointer');
    expect(text(pointer)).toBe('For charts at an oci:// address, create an OCI repository.');
    expect(pointer.querySelector('a')!.getAttribute('href')).toBe('/projects/web/repositories/new/oci');
    await chooseClass(r, 'remote');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    // One preset (Q-HELM-17); picking another preset is R-UI-082's, shown with OCI's four.
    expect(presets.map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([['Prometheus Community', 'true']]);
    expect($(r, '#f-remote-url').value).toBe('https://prometheus-community.github.io/helm-charts/');
    await expectAccessible(r.root);
  });

  it('R-GO-019 a Go remote offers the module mirror in the field, its checksum database the value in the details\' field', async () => {
    const r = await openForm('go', { formats: [GENERIC_FORMAT, GO_FORMAT] });
    stayOnPage();
    expect(text($(r, 'h1'))).toBe('New Go repository');
    await chooseClass(r, 'remote');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([['Go module mirror', 'true']]);
    expect($(r, '#f-remote-url').value).toBe('https://proxy.golang.org/');
    // Both settings stand behind Advanced settings, the preset's database in its field.
    expect($(r, '#f-go-checksumDatabase').closest('.advanced-settings')).not.toBeNull();
    expect(button(r.root, /Advanced settings/).getAttribute('aria-expanded')).toBe('false');
    await openAdvanced(r);
    expect($(r, '#f-go-checksumDatabase').value).toBe('sum.golang.org');
    expect($(r, '#f-go-privatePaths').value).toBe('');
    // Another upstream carries no database: the field follows the URL until it is typed in.
    type($(r, '#f-remote-url'), 'https://goproxy.example.com/');
    await settle(r.fixture);
    expect($(r, '#f-go-checksumDatabase').value).toBe('');
    presets[0]!.click();
    await settle(r.fixture);
    expect($(r, '#f-go-checksumDatabase').value).toBe('sum.golang.org');
    // The preset's value is left to the server, which stores it with the preset's URL.
    await create(r);
    expect(created(r.fake, 'go-remote').go).toBeUndefined();
    await expectAccessible(r.root);
  });

  describe('the settings a well-known upstream carries (R-REPO-062)', () => {
    const KEYS = { debian: 'keys of Debian', ubuntu: 'keys of Ubuntu' };
    const WITH_KEYS: FormatDescriptor = {
      ...DEB_FORMAT,
      upstreamPresets: DEB_FORMAT.upstreamPresets.map((p) => (p.id in KEYS ? { ...p, settingNames: ['upstreamKeys'] } : p)),
    };
    const open = async (setup: (fake: FakeRepositoriesApi) => void = () => undefined) => {
      const r = await openForm('deb', {
        formats: [WITH_KEYS],
        setup: (fake) => {
          for (const [id, upstreamKeys] of Object.entries(KEYS)) fake.presetSettingsResult[`deb/${id}`] = { upstreamKeys };
          setup(fake);
        },
      });
      stayOnPage();
      await chooseClass(r, 'remote');
      await openAdvanced(r);
      return r;
    };
    const keys = (r: Form) => $<HTMLTextAreaElement>(r, '#f-deb-upstreamKeys').value;
    const failed = (r: Form) => r.root.querySelector<HTMLElement>('[data-testid="preset-settings-failed"]');

    it('R-UI-084 are read for the chosen one alone and stand in their fields while its address does', async () => {
      const r = await open();
      expect(keys(r)).toBe(KEYS.debian);
      expect(r.fake.presetSettingsAsked).toEqual(['deb/debian']);
      type($(r, '#f-remote-url'), 'https://apt.example.com/debian/');
      await settle(r.fixture);
      expect(keys(r)).toBe('');
      button(r.root, 'Ubuntu').click();
      await settle(r.fixture);
      expect(keys(r)).toBe(KEYS.ubuntu);
      // Another field asks for nothing again.
      type($(r, '#f-key'), 'ubuntu');
      await settle(r.fixture);
      expect(r.fake.presetSettingsAsked).toEqual(['deb/debian', 'deb/ubuntu']);
      await create(r);
      expect(created(r.fake, 'ubuntu').deb).toBeUndefined();
    });

    it('R-UI-217 show the spinner at their fields while they are read, and the form can be sent', async () => {
      let answer: (settings: { upstreamKeys: string }) => void = () => undefined;
      const r = await open();
      const loading = () => [...r.root.querySelectorAll('.advanced-settings quader-loading')].map(text);
      expect(loading()).toEqual([]);
      vi.spyOn(r.fake, 'presetSettings').mockReturnValue(new Promise((resolve) => (answer = resolve)));
      button(r.root, 'Ubuntu').click();
      // The read stays open, so the page is looked at without waiting for it to rest.
      r.fixture.detectChanges();
      expect(loading()).toEqual(['Loading the settings of this address …']);
      expect(keys(r)).toBe('');
      expect(button(r.root, 'Create repository').disabled).toBe(false);
      // Q-UI-702: a field the person is in does not change under their hands.
      $(r, '#f-deb-upstreamKeys').focus();
      answer({ upstreamKeys: KEYS.ubuntu });
      await settle(r.fixture);
      expect(loading()).toEqual([]);
      expect(keys(r)).toBe('');
      $(r, '#f-deb-upstreamKeys').blur();
      await settle(r.fixture);
      expect(keys(r)).toBe(KEYS.ubuntu);
    });

    it('a failed read says that the repository gets them when it is created, and Retry reads them again', async () => {
      const r = await open((fake) => (fake.presetSettingsError = new ApiError(503, { code: 'unavailable', detail: 'no' }, null)));
      expect(text(failed(r)!.querySelector('p')!)).toBe(
        'The settings that come with this address could not be loaded. Left empty, the repository gets them when it is created.',
      );
      expect(keys(r)).toBe('');
      await expectAccessible(r.root);
      r.fake.presetSettingsError = null;
      button(failed(r)!, 'Retry').click();
      await settle(r.fixture);
      expect(failed(r)).toBeNull();
      expect(keys(r)).toBe(KEYS.debian);
    });

    it('a create after a failed read leaves the member to the server', async () => {
      const r = await open((fake) => (fake.presetSettingsError = new ApiError(503, { code: 'unavailable', detail: 'no' }, null)));
      type($(r, '#f-key'), 'debian-mirror');
      await settle(r.fixture);
      await create(r);
      expect(created(r.fake, 'debian-mirror').deb).toBeUndefined();
    });
  });

  it('R-GO-019 a Go virtual asks its members and deploy target alone, and the remote\'s checksum database leaves with the class', async () => {
    const r = await openForm('go', {
      formats: [GENERIC_FORMAT, GO_FORMAT],
      setup: (fake) =>
        fake.repositories.push(
          { key: 'go-modules', project: 'web', class: 'local', format: 'go' },
          { key: 'go-proxy', project: 'web', class: 'remote', format: 'go' },
        ),
    });
    stayOnPage();
    // The remote first: the preset's database stands in its field, then the class changes.
    await chooseClass(r, 'remote');
    await openAdvanced(r);
    expect($(r, '#f-go-checksumDatabase').value).toBe('sum.golang.org');
    await chooseClass(r, 'virtual');
    expect(r.root.querySelector('#f-go-checksumDatabase')).toBeNull();
    expect(r.root.querySelector('#f-go-privatePaths')).toBeNull();
    const option = (key: string) =>
      [...r.root.querySelectorAll<HTMLElement>('[data-testid="vm-available"] [role="option"]')].find((o) => text(o).startsWith(key))!;
    for (const key of ['go-modules', 'go-proxy']) {
      option(key).click();
      await settle(r.fixture);
      button(r.root, 'Add').click();
      await settle(r.fixture);
    }
    expect($<HTMLSelectElement>(r, '#f-deployTarget').value).toBe('go-modules');
    await create(r);
    const body = created(r.fake, 'go-virtual');
    expect(body.virtual).toEqual({ members: ['go-modules', 'go-proxy'], deployTarget: 'go-modules' });
    expect(body.go).toBeUndefined();
    expect(body.remote).toBeUndefined();
  });

  it('R-RPM-026 an RPM virtual asks for the paths of remote members under Members once a remote member is chosen, never in Advanced settings', async () => {
    const r = await openForm('rpm', {
      formats: [GENERIC_FORMAT, RPM_FORMAT],
      setup: (fake) =>
        fake.repositories.push({ key: 'rpm-local', project: 'web', class: 'local', format: 'rpm' }, { key: 'rocky', project: 'web', class: 'remote', format: 'rpm' }),
    });
    stayOnPage();
    await chooseClass(r, 'virtual');
    await openAdvanced(r);
    expect(r.root.querySelector('#f-rpm-paths')).toBeNull();
    const add = async (key: string) => {
      [...r.root.querySelectorAll<HTMLElement>('[data-testid="vm-available"] [role="option"]')].find((o) => text(o).startsWith(key))!.click();
      await settle(r.fixture);
      button(r.root, 'Add').click();
      await settle(r.fixture);
    };
    await add('rpm-local');
    expect(r.root.querySelector('#f-rpm-paths')).toBeNull();
    await add('rocky');
    const paths = $<HTMLTextAreaElement>(r, 'section[aria-labelledby="g-members"] #f-rpm-paths');
    expect(r.root.querySelectorAll('#f-rpm-paths')).toHaveLength(1);
    await type(paths, '10/BaseOS/x86_64/os\n10/AppStream/x86_64/os');
    await settle(r.fixture);
    await expectAccessible(r.root);
    await create(r);
    const body = created(r.fake, 'rpm-virtual');
    expect(body.virtual).toEqual({ members: ['rpm-local', 'rocky'], deployTarget: 'rpm-local' });
    expect((body as unknown as { rpm: unknown }).rpm).toEqual({ paths: ['10/BaseOS/x86_64/os', '10/AppStream/x86_64/os'] });
  });

  it('R-RPM-027 the distribution of a remote is its host\'s in the field and unwritten; a mirror names it, and a local repository too', async () => {
    const r = await openForm('rpm', { formats: [GENERIC_FORMAT, RPM_FORMAT] });
    stayOnPage();
    const field = () => $<HTMLSelectElement>(r, '#f-rpm-distribution');
    const shown = () => field().options[field().selectedIndex]?.textContent?.trim();
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), 'https://repo.almalinux.org/almalinux/');
    await settle(r.fixture);
    expect(shown()).toBe('AlmaLinux');
    expect([...field().options].map((o) => o.textContent?.trim())).toEqual(['Rocky Linux', 'AlmaLinux', 'openSUSE']);
    type($(r, '#f-remote-url'), 'https://mirror.example.com/rocky/');
    await settle(r.fixture);
    expect(shown()).toBe('None');
    await chooseClass(r, 'local');
    expect(shown()).toBe('None');
    type(field(), '0');
    await settle(r.fixture);
    await create(r);
    expect((created(r.fake, 'rpm-local') as unknown as { rpm: unknown }).rpm).toEqual({ distribution: 'rocky' });
  });

  it('R-RPM-018 R-UI-288 an upstream that signs while no keys are entered fails the stage Signature, offers its key, and Use this key puts it in the field and tests again', async () => {
    const url = 'https://download.vendor.example.com/el10/x86_64/';
    const r = await openForm('rpm', {
      formats: [GENERIC_FORMAT, RPM_FORMAT],
      setup: (fake) => (fake.upstreamTestResult = rpmUpstreamTest(url, 'missing')),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    const signature = $(r, '[data-testid="connection-test"] [data-stage="signature"]');
    expect(text(signature.querySelector('[data-testid="connection-test-reason"]')!)).toContain('no upstream keys are entered');
    // The offer stands in the failed stage with what to compare: the key's user ID, its fingerprint and its creation date (Q-RPM-95).
    const offer = signature.querySelector('[data-testid="upstream-asked-setting"]')!;
    expect(text(offer)).toContain('Compare the fingerprint');
    const shown = Object.fromEntries(
      [...offer.querySelectorAll('dt')].map((dt) => [text(dt), text(dt.nextElementSibling!.querySelector('code') ?? dt.nextElementSibling!)]),
    );
    expect(shown).toEqual({ Key: RPM_OFFERED_KEY.userId, Fingerprint: RPM_OFFERED_KEY.fingerprint, Created: '14.03.2025 (Fri.)' });
    // The fingerprint is a detail of the key, named by its user ID, with its copy action (R-UI-283).
    expect(offer.querySelector('[data-detail] .fingerprint quader-copy-button')).not.toBeNull();
    // Nothing is filled before the click.
    expect($<HTMLTextAreaElement>(r, '#f-rpm-upstreamKeys').value).toBe('');
    expect(r.root.querySelector('.advanced-settings .collapse-region.open')).toBeNull();
    await expectAccessible(r.root);

    r.fake.upstreamTestResult = rpmUpstreamTest(url, 'verified');
    $<HTMLButtonElement>(r, '[data-testid="upstream-use-offer"]').click();
    await settle(r.fixture);
    expect(r.fake.upstreamTests).toHaveLength(2);
    expect(r.fake.upstreamTests[1]!.settings).toEqual({ upstreamKeys: RPM_OFFERED_KEY.value });
    expect(r.root.querySelector('.advanced-settings .collapse-region.open')).not.toBeNull();
    expect($<HTMLTextAreaElement>(r, '#f-rpm-upstreamKeys').value).toBe(RPM_OFFERED_KEY.value);
    expect(text($(r, '[data-testid="connection-test-heading"] strong'))).toContain('The connection works');
    expect(r.root.querySelector('[data-testid="upstream-asked-setting"]')).toBeNull();
  });

  it('R-RPM-018 R-UI-288 a key Quader ships is offered with the well-known registry that carries it, not with the sentence to compare the fingerprint', async () => {
    const url = 'https://downloadcontentcdn.opensuse.org/distribution/leap/15.6/repo/oss/';
    const r = await openForm('rpm', {
      formats: [GENERIC_FORMAT, RPM_FORMAT],
      setup: (fake) => (fake.upstreamTestResult = rpmUpstreamTest(url, 'missing', 'shipped')),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    const offer = $(r, '[data-stage="signature"] [data-testid="upstream-asked-setting"]');
    expect(text($(r, '[data-testid="upstream-key-shipped"]'))).toBe('Quader ships this key for the well-known registry openSUSE.');
    expect(text(offer)).not.toContain('Compare the fingerprint');
    // The preset stands in the sentence, not as a fact of the key's details (Q-RPM-100).
    expect([...offer.querySelectorAll('dt')].map(text)).toEqual(['Key', 'Fingerprint', 'Created']);
    await expectAccessible(r.root);
    r.fake.upstreamTestResult = rpmUpstreamTest(url, 'verified');
    $<HTMLButtonElement>(r, '[data-testid="upstream-use-offer"]').click();
    await settle(r.fixture);
    expect(r.fake.upstreamTests[1]!.settings).toEqual({ upstreamKeys: RPM_OFFERED_KEY.value });
  });

  it('R-RPM-018 R-UI-288 without a key beside the signature, Enter the keys yourself opens Advanced settings at Upstream keys; an unsigned upstream asks nothing', async () => {
    const url = 'https://download.vendor.example.com/el10/x86_64/';
    const r = await openForm('rpm', {
      formats: [GENERIC_FORMAT, RPM_FORMAT],
      setup: (fake) => (fake.upstreamTestResult = rpmUpstreamTest(url, 'missing', false)),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    const asked = $(r, '[data-stage="signature"] [data-testid="upstream-asked-setting"]');
    expect(asked.querySelector('[data-testid="upstream-key-offer"]')).toBeNull();
    expect(r.root.querySelector('[data-testid="upstream-use-offer"]')).toBeNull();
    $<HTMLButtonElement>(r, '[data-testid="upstream-open-setting"]').click();
    await settle(r.fixture);
    // The viewer's press opens it, so it slides as at its own toggle (Q-UI-8322).
    expect(r.root.querySelector('.advanced-settings .collapse-region.open:not(.still)')).not.toBeNull();
    expect(document.activeElement?.id).toBe('f-rpm-upstreamKeys');

    r.fake.upstreamTestResult = rpmUpstreamTest(url, 'unsigned');
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(text($(r, '[data-testid="connection-test-heading"] strong'))).toContain('The connection works');
    expect(r.root.querySelector('[data-testid="upstream-asked-setting"]')).toBeNull();
  });

  it('R-RPM-017 R-UI-288 keys that have expired fail the stage Signature by their names, and Enter the keys yourself unfolds the key file and focuses it', async () => {
    const url = 'https://download.vendor.example.com/el10/x86_64/';
    const r = await openForm('rpm', {
      formats: [GENERIC_FORMAT, RPM_FORMAT],
      setup: (fake) => (fake.upstreamTestResult = rpmUpstreamTest(url, 'expired')),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    type($(r, '#f-rpm-upstreamKeys'), `-----BEGIN PGP PUBLIC KEY BLOCK-----\n${'mDMEZ9Q2ABYJKwYB\n'.repeat(40)}-----END PGP PUBLIC KEY BLOCK-----\n`);
    await settle(r.fixture);
    expect(r.root.querySelector('.whole-text .collapse-region.open')).toBeNull();
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(r.fake.upstreamTests).toHaveLength(1);
    const signature = $(r, '[data-testid="connection-test"] [data-stage="signature"]');
    expect(text(signature.querySelector('[data-testid="connection-test-reason"]')!)).toBe(
      `These keys have expired: ${EXPIRED_KEYS.join(', ')}. Paste the distribution's current key: a distribution often publishes the same key again with a later expiry.`,
    );
    // The names stand in the sentence, not once more as facts; in place of the hint for an empty field stands the way for an archive.
    expect([...signature.querySelectorAll('dt')].map(text)).not.toContain('expiredKey');
    expect(text($(r, '[data-testid="upstream-asked-setting"]'))).toBe(
      'For an archive that no longer changes, switch on “Accept signatures of expired keys” in the advanced settings.Enter the keys yourself',
    );
    $<HTMLButtonElement>(r, '[data-testid="upstream-open-setting"]').click();
    await settle(r.fixture);
    await settle(r.fixture);
    expect(r.root.querySelector('.whole-text .collapse-region.open')).not.toBeNull();
    expect(document.activeElement?.id).toBe('f-rpm-upstreamKeys');
  });

  it('R-DEB-020 R-UI-288 a release past its Valid-Until fails the stage Signature with the setting for an archive, which Show the setting focuses', async () => {
    const url = 'https://archive.ubuntu.com/ubuntu/';
    const passed = upstreamTestPassed(`${url}dists/noble/Release`, 'none');
    const signature = (value: string, over: Partial<ConnectionTestStage> = {}): ConnectionTestStage => testStage('signature', { facts: [{ name: 'validUntil', value }], ...over });
    const r = await openForm('deb', {
      setup: (fake) =>
        (fake.upstreamTestResult = {
          ...passed,
          passed: false,
          stages: [...passed.stages, signature('2026-06-14, date_passed', { state: 'failed', reason: 'valid_until_passed', detail: 'was valid until 2026-06-14' })],
        }),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    type($(r, '#f-deb-upstreamKeys'), `-----BEGIN PGP PUBLIC KEY BLOCK-----\n${'mDMEZ9Q2ABYJKwYB\n'.repeat(40)}-----END PGP PUBLIC KEY BLOCK-----\n`);
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    const stage = $(r, '[data-testid="connection-test"] [data-stage="signature"]');
    expect(text(stage)).toContain('2026-06-14, passed');
    expect(text($(r, '[data-testid="upstream-asked-setting"]'))).toBe(
      'For an archive that no longer changes, switch on “Accept releases past their Valid-Until” in the advanced settings. The signature is still checked.Show the setting',
    );
    $<HTMLButtonElement>(r, '[data-testid="upstream-open-setting"]').click();
    await settle(r.fixture);
    expect(r.root.querySelector('.advanced-settings .collapse-region.open')).not.toBeNull();
    expect(document.activeElement?.id).toBe('f-deb-acceptExpiredReleases');
    // The key file beside it stays folded.
    expect(r.root.querySelector('.whole-text')).not.toBeNull();
    expect(r.root.querySelector('.whole-text .collapse-region.open')).toBeNull();

    r.fake.upstreamTestResult = { ...passed, stages: [...passed.stages, signature('2026-06-14, date_passed, accepted_by_setting')] };
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(text($(r, '[data-testid="connection-test-heading"] strong'))).toContain('The connection works');
    expect(r.root.querySelector('[data-testid="upstream-asked-setting"]')).toBeNull();
  });

  it('R-DEB-020 R-UI-288 a test that asked nothing signed offers Try a suite, which asks the release of the suite named', async () => {
    const url = 'https://packages.example.com/debian/';
    const passed = upstreamTestPassed(url, 'none');
    const r = await openForm('deb', {
      setup: (fake) =>
        (fake.upstreamTestResult = {
          ...passed,
          stages: [...passed.stages, testStage('signature', { state: 'skipped', reason: 'nothing_signed_asked', facts: [{ name: 'upstreamKeys', value: '1' }] })],
        }),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(text($(r, '[data-testid="upstream-try-file"]'))).toContain('Name a suite of the archive to test its release.');
    expect(text($(r, 'label[for="f-remote-test-path"]'))).toBe('Suite');
    type($(r, '#f-remote-test-path'), 'bookworm');
    await settle(r.fixture);
    const release = upstreamTestPassed(`${url}dists/bookworm/Release`, 'none');
    r.fake.upstreamTestResult = {
      ...release,
      passed: false,
      stages: [...release.stages, testStage('signature', { state: 'failed', reason: 'deb_upstream_signature_invalid', detail: 'unknown_key' })],
    };
    button(r.root, 'Try a suite').click();
    await settle(r.fixture);
    expect((r.fake.upstreamTests as { path?: string }[]).map((t) => t.path)).toEqual([undefined, 'dists/bookworm/Release']);
    expect(text($(r, '[data-testid="connection-test"] [data-stage="http"]'))).toContain('dists/bookworm/Release');
    // Another suite can be tried under the failed stage, without the sentence of the skipped one.
    const again = $(r, '[data-stage="signature"] [data-testid="upstream-try-file"]');
    expect(text(again)).not.toContain('Name a suite of the archive');
    expect($(r, '#f-remote-test-path').value).toBe('bookworm');
  });

  it('R-DEB-020 R-UI-288 the keys Quader ships are offered beside expired keys and below a test without keys, and Use these keys replaces what the field holds', async () => {
    const url = 'https://mirror.example.com/debian/';
    const release = upstreamTestPassed(`${url}dists/bookworm/Release`, 'none');
    const value = '-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nmDMEZ9Q2shipped\n-----END PGP PUBLIC KEY BLOCK-----\n';
    const facts = { offeredKey: 'Debian Stable Release Key <release@example.com>', fingerprint: RPM_OFFERED_KEY.fingerprint, created: '2025-03-14', offeredKeys: '9', shippedWith: 'Debian' };
    const offer = { setting: '/deb/upstreamKeys', value, facts: Object.entries(facts).map(([name, v]) => ({ name, value: v })) };
    const signature = (over: Partial<ConnectionTestStage>) => ({ ...release, passed: over.state !== 'failed', stages: [...release.stages, testStage('signature', over)] });
    const r = await openForm('deb', {
      setup: (fake) => (fake.upstreamTestResult = signature({ state: 'failed', reason: 'upstream_keys_expired', detail: 'the key has expired', facts: [{ name: 'expiredKey', value: 'Archive 2022' }], offer })),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    type($(r, '#f-deb-upstreamKeys'), 'an expired key');
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    const asked = $(r, '[data-stage="signature"] [data-testid="upstream-asked-setting"]');
    expect(text($(r, '[data-testid="upstream-key-shipped"]'))).toBe('Quader ships the keys of the well-known registry Debian. This one verifies what the test has read:');
    expect([...asked.querySelectorAll('dt')].map(text)).toEqual(['Key', 'Fingerprint', 'Created']);
    await expectAccessible(r.root);

    // A test that passed without keys offers them below its stages.
    r.fake.upstreamTestResult = signature({ facts: [{ name: 'upstreamKeys', value: 'none' }], offer });
    button(r.root, 'Use these keys').click();
    await settle(r.fixture);
    expect(r.fake.upstreamTests[1]!.settings).toEqual({ upstreamKeys: value });
    expect($<HTMLTextAreaElement>(r, '#f-deb-upstreamKeys').value).toBe(value);
    expect(text($(r, '[data-testid="connection-test-heading"] strong'))).toContain('The connection works');
    expect(r.root.querySelector('[data-testid="connection-test"] [data-testid="upstream-asked-setting"]')).toBeNull();
    expect(text($(r, '[data-testid="upstream-asked-setting"]'))).toContain('Use these keys');

    r.fake.upstreamTestResult = signature({ facts: [{ name: 'upstreamKeys', value: '9' }] });
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="upstream-asked-setting"]')).toBeNull();
  });

  it('R-HELM-021 the line that points to OCI stands on Helm\'s form alone', async () => {
    const r = await openForm('pypi', { formats: [GENERIC_FORMAT, PYPI_FORMAT] });
    expect(r.root.querySelector('.oci-pointer')).toBeNull();
  });

  it('R-GENERIC-031 a generic remote offers GitHub releases in the field and the Flutter SDK beside it, and a create that changes nothing sends no remote member', async () => {
    const r = await openForm('generic');
    stayOnPage();
    await chooseClass(r, 'remote');
    expect(text($(r, 'h1'))).toBe('New generic repository');
    expect($(r, '#f-remote-url').value).toBe('https://github.com/');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([
      ['GitHub releases', 'true'],
      ['Flutter SDK', 'false'],
    ]);
    await create(r);
    expect(created(r.fake, 'generic-remote').remote).toBeUndefined();
  });

  it('R-REPO-062 R-UI-021 the Flutter SDK preset brings the folders the remote delivers as values, which go with another URL until they are edited', async () => {
    const r = await openForm('generic');
    stayOnPage();
    await chooseClass(r, 'remote');
    await openAdvanced(r);
    const mode = () => $(r, 'input[name="delivery-mode"]:checked').value;
    const folders = () => r.root.querySelector<HTMLTextAreaElement>('#f-remote-delivery-allowSections');
    const request = () => text($(r, '.api-request'));
    const url = async (v: string) => {
      type($(r, '#f-remote-url'), v);
      await settle(r.fixture);
    };
    expect([mode(), folders()]).toEqual(['allExceptBlocked', null]);

    button(r.root, 'Flutter SDK').click();
    await settle(r.fixture);
    expect([mode(), folders()?.value]).toEqual(['onlyAllowed', 'flutter_infra_release/**\ndownload.flutter.io/**']);
    button(r.root, /Show as API request/).click();
    await settle(r.fixture);
    expect(request()).toContain('storage.googleapis.com');
    expect(request()).toContain('"onlyAllowed"');
    expect(request()).toContain('"download.flutter.io/**"');
    await expectAccessible(r.root);

    // Another address of the same host is another remote: nothing of the preset stays.
    await url('https://storage.googleapis.com/some-bucket/');
    expect([mode(), folders()]).toEqual(['allExceptBlocked', null]);
    // The address typed is the preset's, however it is spelled.
    await url('https://Storage.googleapis.com');
    expect([mode(), folders()?.value]).toEqual(['onlyAllowed', 'flutter_infra_release/**\ndownload.flutter.io/**']);

    type(folders()!, 'flutter_infra_release/**\n\n fonts/** ');
    await settle(r.fixture);
    await url('https://storage.example.com/');
    expect([mode(), folders()?.value]).toEqual(['onlyAllowed', 'flutter_infra_release/**\n\n fonts/** ']);
    await create(r);
    expect(created(r.fake, 'generic-remote').remote).toEqual({
      url: 'https://storage.example.com/',
      delivery: { mode: 'onlyAllowed', allowSections: ['flutter_infra_release/**', 'fonts/**'] },
    });
  });

  it('R-REPO-062 R-UI-021 what the form shows as allowed alone is sent, also where nothing was edited', async () => {
    const r = await openForm('generic');
    stayOnPage();
    await chooseClass(r, 'remote');
    // The browser reads this address as the preset's, and the server stores it as it is typed.
    type($(r, '#f-remote-url'), 'https://storage.googleapis.com/./');
    await openAdvanced(r);
    expect($(r, 'input[name="delivery-mode"]:checked').value).toBe('onlyAllowed');
    await create(r);
    expect(created(r.fake, 'generic-remote').remote?.delivery).toEqual({
      mode: 'onlyAllowed',
      allowSections: ['flutter_infra_release/**', 'download.flutter.io/**'],
    });
  });

  it('R-REPO-062 R-UI-021 everything chosen over the preset sends the mode alone, and a refused folder stands at its field', async () => {
    const errors = [{ pointer: '/remote/delivery/allowSections/0', code: 'invalid_value', reason: 'pattern', detail: 'the pattern is not valid' }] as const;
    const r = await openForm('generic');
    stayOnPage();
    await chooseClass(r, 'remote');
    button(r.root, 'Flutter SDK').click();
    await settle(r.fixture);
    const refused = vi.spyOn(r.fake, 'create').mockRejectedValueOnce(new ApiError(422, { code: 'validation_failed', detail: 'invalid', errors }, null));
    await create(r);
    expect(refused).toHaveBeenCalledOnce();
    // The error opens Advanced settings, where the field is.
    expect($(r, '#f-remote-delivery-allowSections').getAttribute('aria-invalid')).toBe('true');
    expect(text($(r, 'quader-error-summary'))).toContain('Allowed folders');

    $(r, 'input[name="delivery-mode"][value="allExceptBlocked"]').click();
    await settle(r.fixture);
    expect(r.root.querySelector('#f-remote-delivery-allowSections')).toBeNull();
    await create(r);
    expect(created(r.fake, 'generic-remote').remote).toEqual({ url: 'https://storage.googleapis.com/', delivery: { mode: 'allExceptBlocked' } });
  });

  it('R-UI-021 a remote of a format with package names has no group Delivery: its rules are set on the tab Upstream', async () => {
    const r = await openForm('nuget');
    await chooseClass(r, 'remote');
    await openAdvanced(r);
    expect(r.root.querySelector('quader-create-delivery')).toBeNull();
  });

  it('R-GENERIC-031 a folder the upstream refuses offers Try a file, which tests the named file with path', async () => {
    const r = await openForm('generic', {
      setup: (fake) =>
        (fake.upstreamTestResult = upstreamTestFailed(upstreamTestPassed('https://github.com/', 'none'), 'format', 'probe_not_found', {
          exchange: { method: 'GET', url: 'https://github.com/', status: 404, header: [], body: 'Not Found', bodyCut: false, bodyBinary: false },
        })),
    });
    await chooseClass(r, 'remote');
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    // The probe connects as the remote will: private addresses refused until a holder of write-config allows them (R-GENERIC-033).
    expect(r.fake.upstreamTests).toEqual([{ format: 'generic', remote: { url: 'https://github.com/', extraHosts: [], privateAddresses: false } }]);
    // Try a file stands in the failed stage Format (R-UI-288).
    const tryFile = $(r, '[data-testid="connection-test"] [data-stage="format"] [data-testid="upstream-try-file"]');
    expect(text(tryFile)).toContain('Name a file below it');
    type($(r, '#f-remote-test-path'), '/acme/tool/releases/download/v1.2/tool.tar.gz');
    await settle(r.fixture);
    r.fake.upstreamTestResult = upstreamTestPassed('https://github.com/acme/tool/releases/download/v1.2/tool.tar.gz', 'none');
    button(r.root, 'Try a file').click();
    await settle(r.fixture);
    expect(r.fake.upstreamTests[1]).toEqual({
      format: 'generic',
      remote: { url: 'https://github.com/', extraHosts: [], privateAddresses: false },
      path: 'acme/tool/releases/download/v1.2/tool.tar.gz',
    });
    // The file's test passed: Try a file stays under it, without the sentence on folders, so another file can be tried.
    expect(r.root.querySelector('[data-testid="connection-test"] [data-testid="upstream-try-file"]')).toBeNull();
    expect(text($(r, '[data-testid="upstream-try-file"]'))).not.toContain('Name a file below it');
  });

  it('R-RPM-018 the top of an RPM tree offers Try a folder, and Use this key tests that folder again', async () => {
    const url = 'https://mirror.example.com/rocky/';
    const r = await openForm('rpm', {
      formats: [GENERIC_FORMAT, RPM_FORMAT],
      setup: (fake) =>
        (fake.upstreamTestResult = upstreamTestFailed(upstreamTestPassed(url, 'none'), 'format', 'rpm_root_absent', {
          exchange: { method: 'GET', url: `${url}repodata/repomd.xml`, status: 404, header: [], body: 'Not Found', bodyCut: false, bodyBinary: false },
        })),
    });
    await chooseClass(r, 'remote');
    type($(r, '#f-remote-url'), url);
    await settle(r.fixture);
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(text($(r, '[data-stage="format"] [data-testid="upstream-try-file"]'))).toContain('Folder below the address');
    type($(r, '#f-remote-test-path'), '/10/BaseOS/x86_64/os/');
    await settle(r.fixture);
    r.fake.upstreamTestResult = rpmUpstreamTest(`${url}10/BaseOS/x86_64/os/`, 'missing');
    button(r.root, 'Try a folder').click();
    await settle(r.fixture);
    button(r.root, 'Use this key').click();
    await settle(r.fixture);
    const asked = r.fake.upstreamTests as { path?: string; remote: { url?: string } }[];
    expect(asked.map((t) => t.path)).toEqual([undefined, '10/BaseOS/x86_64/os/repodata/repomd.xml', '10/BaseOS/x86_64/os/repodata/repomd.xml']);
    expect(asked.map((t) => t.remote.url)).toEqual([url, url, url]);
  });

  it('R-GENERIC-031 the member picker of a generic virtual lists the repositories of every format with their format, and starts read-only', async () => {
    const r = await openForm('generic', {
      setup: (fake) =>
        fake.repositories.push(
          { key: 'npm-local', project: 'web', class: 'local', format: 'npm' },
          { key: 'files', project: 'web', class: 'local', format: 'generic' },
          { key: 'npm-other', project: 'data', class: 'local', format: 'npm' },
        ),
    });
    stayOnPage();
    await chooseClass(r, 'virtual');
    const options = () => [...r.root.querySelectorAll<HTMLElement>('[data-testid="vm-available"] [role="option"]')];
    expect(options().map((o) => text(o))).toEqual(expect.arrayContaining([expect.stringMatching(/^files\b.*Generic/), expect.stringMatching(/^npm-local\b.*npm/)]));
    expect(options().some((o) => text(o).startsWith('npm-other'))).toBe(false);
    type($(r, '[data-testid="vm-filter"]'), 'npm');
    await settle(r.fixture);
    expect(options().map((o) => text(o).split(' ')[0])).toEqual(['npm-local']);
    options()[0]!.click();
    await settle(r.fixture);
    button(r.root, 'Add').click();
    await settle(r.fixture);
    await create(r);
    expect(created(r.fake, 'generic-virtual').virtual?.members).toEqual(['npm-local']);
    expect(created(r.fake, 'generic-virtual').virtual?.deployTarget ?? null).toBeNull();
  });

  it('R-UI-082 Test connection under the credentials posts the unsaved section and says the result in words; a change clears it', async () => {
    const r = await openForm('npm');
    await chooseClass(r, 'remote');
    type($<HTMLSelectElement>(r, '#f-remote-authMode'), 'basic');
    await settle(r.fixture);
    type($(r, '#f-remote-username'), 'ci');
    type($(r, '#f-remote-password'), 's3cret');
    await settle(r.fixture);
    const order = [...r.root.querySelectorAll('#f-remote-password, button')].map((el) => el.id || text(el));
    expect(order.indexOf('Test connection')).toBeGreaterThan(order.indexOf('f-remote-password'));
    button(r.root, 'Test connection').click();
    await settle(r.fixture);
    expect(r.fake.upstreamTests).toEqual([
      {
        format: 'npm',
        remote: { url: 'https://registry.npmjs.org/', extraHosts: [], authMode: 'basic', username: 'ci', password: { value: 's3cret' } },
      },
    ]);
    expect(r.fake.upstreamTestProjects).toEqual(['web']);
    expect(text($(r, '[data-testid="connection-test-heading"] strong'))).toContain('The connection works');
    type($(r, '#f-remote-username'), 'other');
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="connection-test"]')).toBeNull();
  });

  it('R-UI-082 R-REPO-076 an OCI remote offers the registries of this installation after the well-known ones; one sets the URL, its hosts follow it, and the create names them', async () => {
    const harbor = { displayName: 'Harbor', url: 'https://harbor.example.com/', extraHosts: [{ pattern: 'harbor.example.com', sendCredentials: true }] };
    const r = await openForm('oci', {
      setup: (fake) => {
        fake.defaultsFor = (project, format, cls) => ({
          ...sampleRepositoryDefaults(OCI_FORMAT, cls),
          registryPresets: cls === 'remote' ? [harbor] : [],
        });
      },
    });
    stayOnPage();
    await chooseClass(r, 'remote');
    const groups = [...r.root.querySelectorAll('quader-upstream-settings [role="group"][aria-labelledby]')].map((g) => text(document.getElementById(g.getAttribute('aria-labelledby')!)!));
    expect(groups.slice(0, 2)).toEqual(['Well-known registries', 'Registries of this installation']);
    // The hint under the field names both kinds of button it offers (R-UI-082).
    expect(text($(r, '#d-remote-url'))).toBe('Choose a well-known registry or one of this installation, or enter the address of another.');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => text(b))).toEqual(['Docker Hub', 'Quay', 'GitHub (ghcr.io)', 'GitLab', 'Harbor']);
    presets[4]!.click();
    await settle(r.fixture);
    expect($(r, '#f-remote-url').value).toBe('https://harbor.example.com/');
    expect(presets.map((b) => b.getAttribute('aria-pressed'))).toEqual(['false', 'false', 'false', 'false', 'true']);
    expect($(r, '#f-remote-extraHosts-0').value).toBe('harbor.example.com');
    type($<HTMLSelectElement>(r, '#f-remote-authMode'), 'basic');
    await settle(r.fixture);
    expect($(r, '#f-remote-password').value).toBe('');
    expect(text($(r, '#d-remote-credential-hosts'))).toBe('The credential is sent to harbor.example.com.');
    type($<HTMLSelectElement>(r, '#f-remote-authMode'), 'none');
    await settle(r.fixture);
    await create(r);
    expect(created(r.fake, 'oci-remote').remote).toEqual({
      url: 'https://harbor.example.com/',
      extraHosts: [{ pattern: 'harbor.example.com', sendCredentials: true }],
    });
  });

  it('R-UI-082 R-REPO-076 the form of a format without well-known registries offers the registries of this installation alone', async () => {
    const r = await openForm('nuget', {
      formats: [NO_PRESETS],
      setup: (fake) => {
        fake.defaultsFor = (project, format, cls) => ({
          ...sampleRepositoryDefaults(NO_PRESETS, cls),
          registryPresets: [{ displayName: 'Feed', url: 'https://nuget.example.com/v3/index.json', extraHosts: [] }],
        });
      },
    });
    await chooseClass(r, 'remote');
    const presets = [...r.root.querySelectorAll<HTMLButtonElement>('[aria-pressed]')];
    expect(presets.map((b) => [text(b), b.getAttribute('aria-pressed')])).toEqual([['Feed', 'false']]);
    expect($(r, '#f-remote-url').value).toBe('');
    expect(text($(r, '#d-remote-url'))).toBe('Choose a registry of this installation or enter the address of another.');
    await expectAccessible(r.root);
  });

  it('R-UI-082 R-UI-086 a format without presets starts with an empty URL that a create asks for', async () => {
    const r = await openForm('nuget', { formats: [NO_PRESETS] });
    await chooseClass(r, 'remote');
    expect(r.root.querySelector('[aria-pressed]')).toBeNull();
    expect($(r, '#f-remote-url').value).toBe('');
    expect(r.root.querySelector('quader-upstream-settings .field-error')).toBeNull();
    await create(r);
    expect(r.fake.createKeys).toEqual([]);
    expect(text($(r, 'quader-upstream-settings .field-error'))).toBe('Enter the address of the registry, such as https://registry.example.com/.');
    expect(text($(r, '[role="alert"]'))).toContain('Upstream URL');
  });

  it('R-UI-081 R-REPO-018 a virtual npm repository is created with its members in order and the first local member as deployment target', async () => {
    const r = await openForm('npm', {
      setup: (fake) =>
        fake.repositories.push(
          { key: 'npm-remote', project: 'web', class: 'remote', format: 'npm' },
          { key: 'npm-local', project: 'web', class: 'local', format: 'npm' },
          { key: 'npm-team', project: 'web', class: 'virtual', format: 'npm' },
          { key: 'npm-other', project: 'data', class: 'local', format: 'npm' },
          { key: 'generic-x', project: 'web', class: 'local', format: 'generic' },
          { key: 'generic-all', project: 'web', class: 'virtual', format: 'generic' },
        ),
    });
    stayOnPage();
    await chooseClass(r, 'virtual');
    const available = () => [...r.root.querySelectorAll('[data-testid="vm-available"] [role="option"]')].map((o) => o.getAttribute('aria-label') ?? text(o));
    // A virtual repository of the format is offered too: nothing contains a repository that is being created.
    expect(available().map((t) => t.split(' ')[0])).toEqual(['npm-local', 'npm-remote', 'npm-team']);
    const option = (key: string) =>
      [...r.root.querySelectorAll<HTMLElement>('[data-testid="vm-available"] [role="option"]')].find((o) => text(o).startsWith(key))!;
    option('npm-local').click();
    await settle(r.fixture);
    button(r.root, 'Add').click();
    await settle(r.fixture);
    option('npm-remote').click();
    await settle(r.fixture);
    button(r.root, 'Add').click();
    await settle(r.fixture);
    expect($<HTMLSelectElement>(r, '#f-deployTarget').value).toBe('npm-local');
    await expectAccessible(r.root);
    await create(r);
    expect(created(r.fake, 'npm-virtual').virtual).toEqual({ members: ['npm-local', 'npm-remote'], deployTarget: 'npm-local' });
  });

  it('R-UI-080 R-UI-043 Show as API request shows the body with a typed password masked and the curl on the base URL', async () => {
    const r = await openForm('npm');
    await chooseClass(r, 'remote');
    type($<HTMLSelectElement>(r, '#f-remote-authMode'), 'bearer');
    await settle(r.fixture);
    type($(r, '#f-remote-password'), 'tok-123');
    await settle(r.fixture);
    // Q-UI-552: a closed section of the form with the app's disclosure, as Advanced settings is; no bare <details>.
    expect(r.root.querySelector('details')).toBeNull();
    const toggle = $<HTMLButtonElement>(r, 'quader-disclosure.api-request h2 button');
    expect(text(toggle)).toContain('Show as API request');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    toggle.click();
    await settle(r.fixture);
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    const request = text($(r, '.api-request'));
    expect(request).toContain('"value": "<the password>"');
    expect(request).not.toContain('tok-123');
    expect(request).toContain("quader_curl --fail -X POST 'https://quader.example.net/api/v1/projects/web/repositories'");
  });

  it('R-UI-080 another class keeps an edited key and the description and starts the Advanced settings afresh', async () => {
    const r = await openForm('npm');
    type($(r, '#f-key'), 'team-npm');
    type($(r, '#f-description'), 'Team packages');
    await openAdvanced(r);
    type($(r, '#f-adminNotes'), 'note');
    await settle(r.fixture);
    await chooseClass(r, 'remote');
    expect($(r, '#f-key').value).toBe('team-npm');
    expect($<HTMLTextAreaElement>(r, '#f-description').value).toBe('Team packages');
    expect($<HTMLTextAreaElement>(r, '#f-adminNotes').value).toBe('');
  });

  it('R-UI-085 every field takes the width of its kind of input; the description is a sentence, as wide as the key above it', async () => {
    const r = await openForm('npm');
    expect($(r, '#f-key').classList.contains('field-w-name')).toBe(true);
    expect($(r, '#f-description').classList.contains('field-w-name')).toBe(true);
    await openAdvanced(r);
    expect($(r, '#f-adminNotes').classList.contains('field-w-full')).toBe(true);
    expect($(r, '#f-includePatterns').classList.contains('field-w-full')).toBe(true);
    expect($(r, '#f-hideExistence').classList.contains('field-w-name')).toBe(true);
  });

  it('R-UI-080 leaving with something typed counts as unsaved; the opened form and a created repository do not', async () => {
    const r = await openForm('npm');
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
    type($(r, '#f-description'), 'x');
    await settle(r.fixture);
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(true);
    stayOnPage();
    await create(r);
    expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
  });

  it('R-UI-080 R-UI-043 a draft kept for a recent sign-in has no password', async () => {
    const r = await openForm('npm', {
      setup: (fake) => (fake.defaultsFor = (_p, _f, cls) => sampleRepositoryDefaults(PACKAGE_FORMAT, cls)),
    });
    await chooseClass(r, 'remote');
    type($<HTMLSelectElement>(r, '#f-remote-authMode'), 'basic');
    await settle(r.fixture);
    type($(r, '#f-remote-password'), 'hunter2');
    await settle(r.fixture);
    (r.fixture.componentInstance as unknown as { keepDraft(): void }).keepDraft();
    expect(storedText()).not.toContain('hunter2');
    expect(r.get(DraftStore).take<{ cls: string }>()?.cls).toBe('remote');
  });

  it('R-UI-021 R-REPO-001 the project is the address\'s, named under the title and never chosen', async () => {
    const r = await openForm('npm', { formats: [PACKAGE_FORMAT] });
    expect(r.root.querySelector('#f-project')).toBeNull();
    expect(text(r.root.querySelector('.page-header-description')!)).toBe('In the project web.');
    stayOnPage();
    type($(r, '#f-description'), 'x');
    await settle(r.fixture);
    await create(r);
    expect(created(r.fake, 'npm-local')?.project).toBe('web');
  });

  describe('a default that arrives while the person is in its field (R-UI-084)', () => {
    /**
     * Renders and lets every answer but the held one arrive. `settle` waits for the app to be stable, which a held answer of
     * `getRepositoryDefaults` (a resource) keeps it from being.
     */
    async function step(r: Form): Promise<void> {
      for (let i = 0; i < 4; i++) {
        await new Promise((go) => setTimeout(go, 0));
        r.fixture.detectChanges();
      }
    }

    /** Holds the next answers of the class's defaults until the returned function is called. */
    function holdDefaults(fake: FakeRepositoriesApi): () => void {
      let release!: () => void;
      fake.defaultsHold = new Promise((go) => (release = go));
      return () => {
        fake.defaultsHold = null;
        release();
      };
    }

    const focus = (el: HTMLElement): boolean => el.dispatchEvent(new Event('focus'));
    const leave = (el: HTMLElement): boolean => el.dispatchEvent(new Event('blur'));

    it('R-UI-084 a person who clicks straight into the empty key gets no suggestion under their hands; it is written when they leave the key untouched', async () => {
      const r = await renderScreen(RepositoryCreate, {
        inputs: { format: 'npm' },
        setup: (get) => ((get(RepositoriesApi) as FakeRepositoriesApi).formatsResult = [PACKAGE_FORMAT]),
      });
      const fake = r.get(RepositoriesApi) as FakeRepositoriesApi;
      const release = holdDefaults(fake);
      // The router binds the project after the page opened: the defaults are asked then, and held.
      r.fixture.componentRef.setInput('project', 'web');
      await step(r);
      const key = $(r, '#f-key');
      expect(key.value).toBe('');
      focus(key);
      await step(r);
      release();
      await settle(r.fixture);
      expect(key.value).toBe('');
      leave(key);
      await settle(r.fixture);
      expect(key.value).toBe('npm-local');
      expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
    });

    it('R-UI-084 a suggestion that arrives between the focus and the first character never joins the typed key', async () => {
      const r = await openForm('npm', { formats: [PACKAGE_FORMAT] });
      const key = $(r, '#f-key');
      expect(key.value).toBe('npm-local');
      const release = holdDefaults(r.fake);
      $(r, 'input[name="class"][value="remote"]').click();
      await step(r);
      focus(key);
      await step(r);
      release();
      await settle(r.fixture);
      // The field the person is in keeps what it showed; before Q-UI-702 it became npm-remote here, and the typing went after it.
      expect(key.value).toBe('npm-local');
      type(key, 'npm-mine');
      await settle(r.fixture);
      leave(key);
      await settle(r.fixture);
      expect(key.value).toBe('npm-mine');
      stayOnPage();
      await create(r);
      expect(created(r.fake, 'npm-mine')).toBeDefined();
    });

    it('R-UI-084 a key left untouched takes the class’s suggestion when it is left', async () => {
      const r = await openForm('npm', { formats: [PACKAGE_FORMAT] });
      const key = $(r, '#f-key');
      const release = holdDefaults(r.fake);
      $(r, 'input[name="class"][value="remote"]').click();
      await step(r);
      focus(key);
      await step(r);
      release();
      await settle(r.fixture);
      expect(key.value).toBe('npm-local');
      leave(key);
      await settle(r.fixture);
      expect(key.value).toBe('npm-remote');
      expect(r.fixture.componentInstance.hasUnsavedChanges()).toBe(false);
    });

    it('R-UI-084 a cache period that arrives while its field has the focus is shown once the field is left', async () => {
      const r = await openForm('npm', {
        formats: [PACKAGE_FORMAT],
        setup: (fake) =>
          (fake.defaultsFor = (_p, _f, cls) => {
            const d = sampleRepositoryDefaults(PACKAGE_FORMAT, cls);
            const remote = (d.repository as Record<string, unknown>)['remote'] as { cache: { metadataTtlSeconds: number } } | undefined;
            if (remote) remote.cache.metadataTtlSeconds = 600;
            return d;
          }),
      });
      const release = holdDefaults(r.fake);
      $(r, 'input[name="class"][value="remote"]').click();
      await step(r);
      const period = $(r, '#f-remote-cache-metadataTtlSeconds');
      expect(period.value).toBe('');
      focus(period);
      await step(r);
      release();
      await settle(r.fixture);
      expect(period.value).toBe('');
      leave(period);
      await settle(r.fixture);
      expect(period.value).toBe('600');
    });

    it('R-UI-084 a mirror interval that arrives while its field has the focus is shown once the field is left', async () => {
      const r = await openForm('npm', { formats: [PACKAGE_FORMAT] });
      await openAdvanced(r);
      const release = holdDefaults(r.fake);
      $(r, 'input[name="class"][value="remote"]').click();
      await step(r);
      const mirror = $(r, 'input[name="remote-mode"][value="mirror"]');
      mirror.checked = true;
      mirror.dispatchEvent(new Event('change', { bubbles: true }));
      await step(r);
      const interval = $(r, '#f-remote-mirror-intervalSeconds');
      expect(interval.value).toBe('');
      focus(interval);
      await step(r);
      release();
      await settle(r.fixture);
      expect(interval.value).toBe('');
      leave(interval);
      await settle(r.fixture);
      expect(interval.value).toBe('3600');
    });
  });
});
