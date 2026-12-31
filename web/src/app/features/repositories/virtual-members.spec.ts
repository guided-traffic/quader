import { outputToObservable, toSignal } from '@angular/core/rxjs-interop';
import { TestBed } from '@angular/core/testing';
import { scan } from 'rxjs';
import { IndexStateApi } from '../../api/index-state-api';
import { ApiError } from '../../api/problem';
import { Repository, RepositoriesApi } from '../../api/repositories-api';
import { FakeIndexStateApi } from '../../api/testing/fakes-index-state';
import { FakeRepositoriesApi, FakeRepository, PACKAGE_FORMAT } from '../../api/testing/fakes-catalog';
import { UpstreamApi } from '../../api/upstream-api';
import { FakeUpstreamApi } from '../../api/testing/fakes-upstream';
import { button, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { MemberChange, VirtualMembers, decisionText, explainPathHint, readPath } from './virtual-members';

const repo = (key: string, cls: 'local' | 'remote' | 'virtual', extra: Partial<FakeRepository> = {}, project = 'web'): FakeRepository =>
  ({ key, project, class: cls, format: 'npm', description: '', disabled: false, ...extra }) as FakeRepository;

/** The stored expansion of a member list without virtual members: each member, reached directly (R-REPO-018). */
const flat = (members: string[]) => members.map((key) => ({ key, chain: [] as string[] }));

const virtualDoc = (members: string[], deployTarget: string | null = null, effectiveMembers = flat(members)): Repository =>
  ({ key: 'npm-all', project: 'web', class: 'virtual', format: 'npm', layout: 'npm', virtual: { members, deployTarget, effectiveMembers } }) as unknown as Repository;

async function render(
  options: {
    members?: string[];
    target?: string | null;
    effective?: { key: string; chain: string[] }[];
    canWrite?: boolean;
    failure?: ApiError | null;
    candidatesFail?: ApiError;
  } = {},
) {
  const members = options.members ?? ['npm-local'];
  const r = await renderScreen(VirtualMembers, {
    inputs: {
      repo: virtualDoc(members, options.target ?? null, options.effective ?? flat(members)),
      canWrite: options.canWrite ?? true,
      failure: options.failure ?? null,
    },
    setup: (get) => {
      const api = get(RepositoriesApi) as FakeRepositoriesApi;
      api.repositories = [
        repo('npm-all', 'virtual', { virtual: { members: options.members ?? ['npm-local'] } } as Partial<FakeRepository>),
        repo('npm-local', 'local'),
        repo('npm-team', 'local'),
        repo('npm-remote', 'remote'),
        repo('npm-other-virtual', 'virtual', { virtual: { members: ['npm-team'] } } as Partial<FakeRepository>),
        // npm-outer contains npm-all through npm-mid: neither may become its member, it would close a cycle (R-REPO-018).
        repo('npm-outer', 'virtual', { virtual: { members: ['npm-mid'] } } as Partial<FakeRepository>),
        repo('npm-mid', 'virtual', { virtual: { members: ['npm-all'] } } as Partial<FakeRepository>),
        repo('pypi-virtual', 'virtual', { format: 'pypi', virtual: { members: [], deployTarget: null } } as Partial<FakeRepository>),
        repo('npm-elsewhere', 'local', {}, 'other'),
        repo('files', 'local', { format: 'generic' }),
        repo('npm-gone', 'local', { lifecycle: 'deleting' } as Partial<FakeRepository>),
      ];
      const fail = options.candidatesFail;
      if (fail) {
        const listAll = api.listAll.bind(api);
        api.listAll = async () => {
          api.listAll = listAll;
          throw fail;
        };
      }
    },
  });
  const saves = TestBed.runInInjectionContext(() =>
    toSignal(outputToObservable(r.fixture.componentInstance.save).pipe(scan((all, c) => [...all, c], [] as MemberChange[])), {
      initialValue: [] as MemberChange[],
    }),
  );
  const reloads = TestBed.runInInjectionContext(() =>
    toSignal(outputToObservable(r.fixture.componentInstance.reload).pipe(scan((n) => n + 1, 0)), { initialValue: 0 }),
  );
  await settle(r.fixture);
  return { ...r, saves, reloads, api: r.get(RepositoriesApi) as FakeRepositoriesApi };
}

const keys = (root: ParentNode, box: 'vm-available' | 'vm-members'): string[] =>
  [...root.querySelectorAll(`[data-testid="${box}"] [role="option"]`)].map((o) => o.querySelector('[translate="no"]')!.textContent!.trim());

const option = (root: ParentNode, box: 'vm-available' | 'vm-members', key: string): HTMLElement => {
  const o = [...root.querySelectorAll<HTMLElement>(`[data-testid="${box}"] [role="option"]`)].find((e) => e.querySelector('[translate="no"]')?.textContent?.trim() === key);
  if (!o) throw new Error(`no option ${key} in ${box}`);
  return o;
};

async function click(fixture: Parameters<typeof settle>[0], el: HTMLElement): Promise<void> {
  el.click();
  await settle(fixture);
}

const live = (root: ParentNode): string => text(root.querySelector('[data-testid="vm-live"]')!);

describe('Virtual repository member editor (R-UI-022)', () => {
  it('R-UI-216 candidates that could not be read are a notice, never an empty pool, and come back with its Retry', async () => {
    const r = await render({ candidatesFail: new ApiError(502, null, null, null, { call: { method: 'GET', path: '/api/v1/repositories' } }) });
    expect(r.root.querySelector('[data-testid="error-notice"]')?.textContent).toContain('The server did not answer through the gateway in front of it.');
    button(r.root, 'Retry').click();
    await settle(r.fixture);
    expect(r.root.querySelector('[data-testid="error-notice"]')).toBeNull();
    expect(text(r.root)).toContain('npm-team');
  });

  it('R-UI-022 R-REPO-018 offers the repositories of the own project and format that are not members, a virtual one only where it does not contain this one, in two listboxes', async () => {
    const { root } = await render({ members: ['npm-local'] });
    expect(keys(root, 'vm-available')).toEqual(['npm-other-virtual', 'npm-remote', 'npm-team']);
    expect(text(option(root, 'vm-available', 'npm-other-virtual'))).toContain('Virtual');
    expect(keys(root, 'vm-members')).toEqual(['npm-local']);
    const boxes = [...root.querySelectorAll('[role="listbox"]')];
    expect(boxes).toHaveLength(2);
    expect(boxes.every((b) => b.hasAttribute('aria-labelledby'))).toBe(true);
    await expectAccessible(root);
  });

  it('R-GENERIC-031 a generic virtual repository offers the repositories of every format, each with its format, and a search narrows them', async () => {
    const r = await renderScreen(VirtualMembers, {
      inputs: {
        repo: { key: 'generic-all', project: 'web', class: 'virtual', format: 'generic', layout: 'generic', virtual: { members: ['files'], deployTarget: null } } as unknown as Repository,
        canWrite: true,
        failure: null,
      },
      setup: (get) => {
        const api = get(RepositoriesApi) as FakeRepositoriesApi;
        api.formatsResult = [...api.formatsResult, PACKAGE_FORMAT];
        api.repositories = [
          repo('generic-all', 'virtual', { format: 'generic' }),
          repo('files', 'local', { format: 'generic' }),
          repo('files-remote', 'remote', { format: 'generic' }),
          repo('npm-local', 'local'),
          repo('npm-elsewhere', 'local', {}, 'other'),
        ];
      },
    });
    await settle(r.fixture);
    expect(keys(r.root, 'vm-available')).toEqual(['files-remote', 'npm-local']);
    expect(text(option(r.root, 'vm-available', 'npm-local'))).toContain('npm');
    expect(text(option(r.root, 'vm-available', 'files-remote'))).toContain('Generic');
    type(r.root.querySelector<HTMLInputElement>('[data-testid="vm-filter"]')!, 'npm');
    await settle(r.fixture);
    expect(keys(r.root, 'vm-available')).toEqual(['npm-local']);
    await expectAccessible(r.root);
  });

  it('R-UI-215 the lists grow the page: no list box of the picker scrolls by itself', async () => {
    const { root } = await render({ members: ['npm-local'] });
    const boxes = [...root.querySelectorAll<HTMLElement>('quader-member-picker [role="listbox"]')];
    expect(boxes.length).toBeGreaterThan(1);
    // The render check inner-scroll holds the whole page in a browser; jsdom reads the stylesheet's overflow.
    expect(boxes.map((b) => getComputedStyle(b).overflowY)).toEqual(boxes.map(() => 'visible'));
  });

  it('R-UI-022 Add appends the picked repositories, Move up, Move down and Move to top reorder, and the live region says where it went', async () => {
    const { fixture, root } = await render({ members: ['npm-local'] });
    await click(fixture, option(root, 'vm-available', 'npm-team'));
    await click(fixture, button(root, 'Add'));
    expect(keys(root, 'vm-members')).toEqual(['npm-local', 'npm-team']);
    expect(live(root)).toBe('npm-team added at position 2 of 2');

    await click(fixture, option(root, 'vm-available', 'npm-remote'));
    await click(fixture, button(root, 'Add'));
    expect(keys(root, 'vm-members')).toEqual(['npm-local', 'npm-team', 'npm-remote']);

    await click(fixture, button(root, 'Move to top'));
    expect(keys(root, 'vm-members')).toEqual(['npm-remote', 'npm-local', 'npm-team']);
    expect(live(root)).toBe('npm-remote moved to position 1 of 3');
    expect(button(root, 'Move up').disabled).toBe(true);
    expect(button(root, 'Move to top').disabled).toBe(true);

    await click(fixture, button(root, 'Move down'));
    expect(keys(root, 'vm-members')).toEqual(['npm-local', 'npm-remote', 'npm-team']);
    expect(live(root)).toBe('npm-remote moved to position 2 of 3');
    await click(fixture, button(root, 'Move up'));
    expect(keys(root, 'vm-members')).toEqual(['npm-remote', 'npm-local', 'npm-team']);
  });

  it('R-UI-022 the move buttons are off without a selected member, and Move down is off at the end', async () => {
    const { fixture, root } = await render({ members: ['npm-local', 'npm-team'] });
    for (const label of ['Remove', 'Move up', 'Move down', 'Move to top']) expect(button(root, label).disabled, label).toBe(true);
    await click(fixture, option(root, 'vm-members', 'npm-team'));
    expect(button(root, 'Move down').disabled).toBe(true);
    expect(button(root, 'Move up').disabled).toBe(false);
  });

  it('R-UI-022 Alt with the arrow keys or Home moves the selected member', async () => {
    const { fixture, root } = await render({ members: ['npm-local', 'npm-team', 'npm-remote'] });
    await click(fixture, option(root, 'vm-members', 'npm-team'));
    const box = root.querySelector<HTMLElement>('[data-testid="vm-members"]')!;
    const press = async (key: string) => {
      box.dispatchEvent(new KeyboardEvent('keydown', { key, altKey: true, bubbles: true, cancelable: true }));
      await settle(fixture);
    };
    await press('ArrowDown');
    expect(keys(root, 'vm-members')).toEqual(['npm-local', 'npm-remote', 'npm-team']);
    await press('Home');
    expect(keys(root, 'vm-members')).toEqual(['npm-team', 'npm-local', 'npm-remote']);
    await press('ArrowUp');
    expect(keys(root, 'vm-members')).toEqual(['npm-team', 'npm-local', 'npm-remote']);
  });

  it('R-UI-022 Remove takes the member out and clears the default deployment target when it was the target', async () => {
    const { fixture, root } = await render({ members: ['npm-local', 'npm-team'], target: 'npm-local' });
    await click(fixture, option(root, 'vm-members', 'npm-local'));
    await click(fixture, button(root, 'Remove'));
    expect(keys(root, 'vm-members')).toEqual(['npm-team']);
    expect(keys(root, 'vm-available')).toContain('npm-local');
    expect(live(root)).toContain('npm-local removed');
    expect(live(root)).toContain('deployment target is now none');
    expect(root.querySelector<HTMLSelectElement>('select[name="deployTarget"]')!.value).toBe('');
  });

  it('R-UI-022 the default deployment target is chosen among the local members only', async () => {
    const { fixture, root, saves } = await render({ members: ['npm-local', 'npm-remote'] });
    const select = root.querySelector<HTMLSelectElement>('select[name="deployTarget"]')!;
    expect([...select.options].map((o) => o.value)).toEqual(['', 'npm-local']);
    type(select, 'npm-local');
    await settle(fixture);
    button(root, /Save changes/).click();
    await settle(fixture);
    expect(saves()).toEqual([{ members: ['npm-local', 'npm-remote'], deployTarget: 'npm-local' }]);
  });

  it('R-UI-022 a user adds two members, reorders them and saves: the change carries that order', async () => {
    const { fixture, root, saves } = await render({ members: [] });
    expect(button(root, /Save changes/).disabled).toBe(true);
    await click(fixture, option(root, 'vm-available', 'npm-remote'));
    await click(fixture, button(root, 'Add'));
    await click(fixture, option(root, 'vm-available', 'npm-team'));
    await click(fixture, button(root, 'Add'));
    await click(fixture, button(root, 'Move to top'));
    button(root, /Save changes/).click();
    await settle(fixture);
    expect(saves()).toEqual([{ members: ['npm-team', 'npm-remote'], deployTarget: null }]);
  });

  it('R-UI-022 Discard changes restores the stored members', async () => {
    const { fixture, root } = await render({ members: ['npm-local'] });
    await click(fixture, option(root, 'vm-available', 'npm-team'));
    await click(fixture, button(root, 'Add'));
    await click(fixture, button(root, 'Discard changes'));
    expect(keys(root, 'vm-members')).toEqual(['npm-local']);
    expect(button(root, /Save changes/).disabled).toBe(true);
  });

  it('R-UI-022 a cycle or any refusal the server points at a member is shown on that member', async () => {
    const failure = new ApiError(
      422,
      { code: 'validation_failed', errors: [{ pointer: '/virtual/members/1', code: 'invalid_value', reason: 'nesting', detail: 'npm-team would create a cycle.' }] },
      null,
    );
    const { root } = await render({ members: ['npm-local', 'npm-team'], failure });
    const errors = [...root.querySelectorAll('[data-testid="vm-member-error"]')];
    expect(errors).toHaveLength(1);
    expect(option(root, 'vm-members', 'npm-team').contains(errors[0]!)).toBe(true);
    expect(option(root, 'vm-members', 'npm-team').getAttribute('aria-invalid')).toBe('true');
    expect(root.querySelector('quader-error-notice')).toBeNull();
  });

  it('R-UI-022 a 412 tells the stored repository changed and offers to load it', async () => {
    const failure = new ApiError(412, { code: 'precondition_failed' }, null);
    const { root, reloads } = await render({ failure });
    button(root, 'Load the stored repository').click();
    expect(reloads()).toBe(1);
  });

  it('R-UI-022 without the right to change the configuration the lists are shown and nothing can be changed or saved', async () => {
    const { root } = await render({ canWrite: false });
    expect([...root.querySelectorAll('button')].map((b) => text(b))).not.toContain('Save changes (members)');
    expect(button(root, 'Add').disabled).toBe(true);
  });

  it('R-UI-022 R-REPO-018 the effective resolution order is the stored expansion with each chain and the deployment target marked', async () => {
    const { root } = await render({
      members: ['npm-local', 'npm-other-virtual', 'npm-remote'],
      target: 'npm-local',
      effective: [
        { key: 'npm-local', chain: [] },
        { key: 'npm-team', chain: ['npm-other-virtual'] },
        { key: 'npm-remote', chain: [] },
      ],
    });
    const order = [...root.querySelectorAll('[data-testid="vm-effective"] li')].map((li) => text(li));
    expect(order).toEqual(['npm-local Local Deployment target', 'npm-team Local through npm-other-virtual', 'npm-remote Remote']);
    expect(text(option(root, 'vm-members', 'npm-other-virtual'))).toContain('Virtual');
    await expectAccessible(root);
  });

  it('R-REPO-018 members whose virtual members hold nothing say so instead of an empty list', async () => {
    const { root } = await render({ members: ['npm-other-virtual'], effective: [] });
    expect(root.querySelector('[data-testid="vm-effective"]')).toBeNull();
    expect(text(root)).toContain('Its virtual members hold no local or remote repository.');
  });

  it('R-UI-022 the effective resolution order is the saved list with the deployment target marked, and a path is explained member by member', async () => {
    const { fixture, root, api } = await render({ members: ['npm-local', 'npm-remote'], target: 'npm-local' });
    const order = [...root.querySelectorAll('[data-testid="vm-effective"] li')].map((li) => text(li));
    expect(order).toEqual(['npm-local Local Deployment target', 'npm-remote Remote']);

    api.resolutionFor = (ref, path) => ({
      repository: ref,
      descriptor: { path, kind: 'metadata', package: path },
      decidedBy: { claim: 'lodash', claimedBy: ['npm-local'] },
      members: [
        { key: 'npm-local', class: 'local', decision: 'hit' },
        { key: 'npm-remote', class: 'remote', decision: 'claimed-elsewhere' },
      ],
      unreadableMembers: 2,
    });
    type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, 'lodash');
    await settle(fixture);
    button(root, 'Explain').click();
    await settle(fixture);
    expect(api.resolutionCalls).toEqual([{ ref: 'web/npm-all', path: 'lodash' }]);
    const x = root.querySelector('[data-testid="vm-explanation"]')!;
    expect(text(x)).toContain('matches the claim lodash.');
    const rows = [...x.querySelectorAll('tbody tr')].map((tr) => [...tr.children].map((c) => text(c)));
    expect(rows).toEqual([
      ['npm-local', 'Holds it and would serve it'],
      ['npm-remote', 'Not asked: another repository claims this name'],
    ]);
    expect(text(x)).toContain('2 members are not shown.');
    await expectAccessible(root);
  });

  it('R-UI-022 R-EP-018 members the explanation counts and does not name are said by their number alone', async () => {
    const { fixture, root, api } = await render({ members: ['npm-local', 'npm-remote'] });
    for (const [n, said] of [
      [0, null],
      [1, 'One member is not shown.'],
      [2, '2 members are not shown.'],
    ] as const) {
      api.resolutionFor = (ref, path) => ({ repository: ref, descriptor: { path, kind: 'metadata', package: path }, members: [], unreadableMembers: n });
      type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, `lodash-${n}`);
      await settle(fixture);
      button(root, 'Explain').click();
      await settle(fixture);
      const unnamed = root.querySelector('[data-testid="vm-explanation"] [data-testid="vm-unnamed"]');
      expect(unnamed && text(unnamed)).toBe(said);
      expect(root.querySelector('[data-testid="vm-explanation"] table')).toBeNull();
    }
  });

  it('R-UI-022 R-OCI-027 a member another claim or pin rule decides names it under its decision, whichever name of the image is explained', async () => {
    const { fixture, root, api } = await render({ members: ['npm-local', 'npm-remote'] });
    const line = async (typed: string, decidedBy: { claim?: string; pin?: string; claimedBy?: string[] }): Promise<string[]> => {
      api.resolutionFor = (ref, path) => ({
        repository: ref,
        descriptor: { path, kind: 'metadata', package: typed, version: 'latest' },
        members: [
          { key: 'npm-local', class: 'local', decision: 'miss' },
          { key: 'npm-remote', class: 'remote', decision: decidedBy.pin ? 'pinned-out' : 'claimed-elsewhere', decidedBy },
        ],
        unreadableMembers: 0,
      });
      type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, `${typed}/manifests/latest`);
      await settle(fixture);
      button(root, 'Explain').click();
      await settle(fixture);
      return [...root.querySelectorAll('[data-testid="vm-explanation"] tbody td')].map((td) => text(td));
    };
    expect(await line('library/nginx', { claim: 'nginx', claimedBy: ['npm-local'] })).toEqual([
      'Does not hold it',
      'Not asked: another repository claims this name Decided by the claim nginx: for this member nginx and library/nginx are one image.',
    ]);
    await expectAccessible(root);
    expect((await line('nginx', { pin: 'library/*' }))[1]).toBe(
      'Not asked: a pin rule names other members for this package Decided by the pin rule library/*: for this member nginx and library/nginx are one image.',
    );
  });

  it('R-UI-022 R-REPO-019 a path that names nothing a member stores is said so, without Retry; the next path is explained', async () => {
    const { fixture, root, api } = await render({ members: ['npm-local'] });
    api.resolutionError = new ApiError(
      422,
      { code: 'not_applicable', detail: 'The path "-/v1/search" names no file or document a member stores.' },
      'rid-422',
      null,
      { call: { method: 'GET', path: '/api/v1/projects/web/repositories/npm-all/resolution?path=-%2Fv1%2Fsearch' } },
    );
    type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, '-/v1/search');
    await settle(fixture);
    button(root, 'Explain').click();
    await settle(fixture);
    const notice = root.querySelector('[data-testid="error-notice"]')!;
    expect(text(notice.querySelector('.text')!)).toBe(
      "This path names no file or document that a member stores: the virtual repository answers it without its members, as it does a service index, a listing or a search. Explain the path of a package's file or document instead.",
    );
    expect([...notice.querySelectorAll('.actions button')].map((b) => b.textContent!.replace('content_copy', '').trim())).toEqual(['Copy report']);
    await expectAccessible(root);

    api.resolutionError = null;
    type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, 'lodash');
    await settle(fixture);
    button(root, 'Explain').click();
    await settle(fixture);
    expect(root.querySelector('[data-testid="error-notice"]')).toBeNull();
    expect(root.querySelector('[data-testid="vm-explanation"]')).not.toBeNull();
  });

  it('R-UI-022 R-REPO-019 the explanation names the stored path it read under the path asked, only where it is another path', async () => {
    const { fixture, root, api } = await render({ members: ['npm-local'] });
    const stored: Record<string, string> = { 'lodash/1.2.0': 'lodash', 'lodash': 'lodash', '/@acme%2fui/': '@acme/ui' };
    api.resolutionFor = (ref, path) => ({
      repository: ref,
      descriptor: { path: stored[path]!, kind: 'metadata', package: stored[path]! },
      members: [{ key: 'npm-local', class: 'local', decision: 'hit' }],
      unreadableMembers: 0,
    });
    const explain = async (path: string): Promise<Element> => {
      type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, path);
      await settle(fixture);
      button(root, 'Explain').click();
      await settle(fixture);
      return root.querySelector('[data-testid="vm-explanation"]')!;
    };
    const x = await explain('lodash/1.2.0');
    expect(text(x.querySelector('[data-testid="vm-reads"]')!)).toBe('Reads lodash');
    expect(x.firstElementChild?.getAttribute('data-testid')).toBe('vm-reads');
    await expectAccessible(root);
    // The next path typed changes nothing until it is explained: the line belongs to the path the explanation answers.
    type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, 'lodash');
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="vm-reads"]')!)).toBe('Reads lodash');
    expect((await explain('lodash')).querySelector('[data-testid="vm-reads"]')).toBeNull();
    expect((await explain('/@acme%2fui/')).querySelector('[data-testid="vm-reads"]')).toBeNull();
  });

  it('R-UI-022 the stored path is shown where it names another document, not where it is the path asked in another spelling', () => {
    expect(readPath('lodash/1.2.0', 'lodash')).toBe('lodash');
    expect(readPath('gpt2/resolve/main/config.json', 'api/models/gpt2/revision/main')).toBe('api/models/gpt2/revision/main');
    expect(readPath('v3/flatcontainer/acme.widgets/index.json', 'acme.widgets/index.json')).toBe('acme.widgets/index.json');
    expect(readPath('simple/six/', 'simple/six')).toBeNull();
    expect(readPath(' /lodash ', 'lodash')).toBeNull();
    expect(readPath('@acme%2Fui', '@acme/ui')).toBeNull();
    expect(readPath('api/models/gpt2/revision/refs%2Fpr%2F1', 'api/models/gpt2/revision/refs%2Fpr%2F1')).toBeNull();
    expect(readPath('a%zz', 'a%zz')).toBeNull();
  });

  it('R-UI-022 every decision of the explanation has words, and an unknown one is shown as sent', () => {
    for (const d of ['hit', 'miss', 'negative', 'disabled', 'not_admitted', 'pinned-out', 'claimed-elsewhere', 'refused-claimed', 'not-allowed', 'no-read', 'no-cache-fill', 'offline', 'circuit-open']) {
      expect(decisionText(d), d).not.toBe(d);
    }
    expect(decisionText('not-allowed')).toBe('Refused: its delivery rules do not allow this package or version');
    expect(decisionText('something-new')).toBe('something-new');
  });

  it('R-UI-022 R-REPO-019 the hint of Explain a path gives the path as the format\'s client sends it, from one table', async () => {
    const { root } = await render();
    expect(text(root.querySelector('form.explain .hint')!)).toBe(
      'The path as a package client sends it, for example @acme/util/-/util-1.4.0.tgz.',
    );
    expect(explainPathHint('rubygems')).toBe('The path as a package client sends it, for example gems/rack-3.2.9.gem.');
    expect(explainPathHint('apk')).toBe('The path as a package client sends it, for example x86_64/hello-1.0-r0.apk.');
    // A format the table does not name (one without the class virtual, one the server added since) gets the sentence without one.
    expect(explainPathHint('clamav')).toBe('The path as a package client sends it.');
  });
});

describe('A well-known repository as a member (R-UI-189)', () => {
  async function renderNpm(
    members: string[],
    options: {
      capabilities?: readonly string[];
      canWrite?: boolean;
      upstream?: (a: FakeUpstreamApi) => void;
      repositories?: FakeRepository[];
    } = {},
  ) {
    const r = await renderScreen(VirtualMembers, {
      inputs: { repo: virtualDoc(members), canWrite: options.canWrite ?? true },
      ...(options.capabilities ? { capabilities: options.capabilities } : {}),
      setup: (get) => {
        const api = get(RepositoriesApi) as FakeRepositoriesApi;
        api.formatsResult = [PACKAGE_FORMAT];
        api.repositories = options.repositories ?? [repo('npm-all', 'virtual'), repo('npm-local', 'local')];
        options.upstream?.(get(UpstreamApi) as FakeUpstreamApi);
      },
    });
    const saves = TestBed.runInInjectionContext(() =>
      toSignal(outputToObservable(r.fixture.componentInstance.save).pipe(scan((all, c) => [...all, c], [] as MemberChange[])), {
        initialValue: [] as MemberChange[],
      }),
    );
    await settle(r.fixture);
    return { ...r, saves };
  }

  it('R-UI-189 the picker of an npm virtual repository offers npm-local and, under Upstream registries, upstream/npmjs while it is on; adding it saves both', async () => {
    const { fixture, root, saves } = await renderNpm([], { upstream: (a) => a.set('npmjs', { state: 'active' }) });
    expect(keys(root, 'vm-available')).toEqual(['npm-local']);
    const group = root.querySelector('[data-testid="vm-upstream"]')!;
    expect(text(root.querySelector(`#${group.getAttribute('aria-labelledby')}`)!)).toBe('Upstream registries');
    const npmjs = group.querySelector<HTMLElement>('[role="option"]')!;
    expect(text(npmjs)).toContain('npm public registry');
    expect(text(npmjs)).toContain('upstream/npmjs');
    expect(npmjs.querySelector('.badge')).toBeNull();

    await click(fixture, option(root, 'vm-available', 'npm-local'));
    await click(fixture, npmjs);
    await click(fixture, button(root, 'Add'));
    expect(keys(root, 'vm-members')).toEqual(['npm-local', 'upstream/npmjs']);
    expect(root.querySelector('[data-testid="vm-upstream"]')).toBeNull();
    button(root, /Save changes/).click();
    await settle(fixture);
    expect(saves()).toEqual([{ members: ['npm-local', 'upstream/npmjs'], deployTarget: null }]);
    await expectAccessible(root);
  });

  it('R-UI-189 a registry that is off is not offered; a member that names it keeps its place with its badge and sentence', async () => {
    const offered = await renderNpm([]);
    expect(offered.root.querySelector('[data-testid="vm-upstream"]')).toBeNull();
    expect(text(offered.root)).not.toContain('Upstream registries');

    const { root } = await renderNpm(['npm-local', 'upstream/npmjs']);
    expect(root.querySelector('[data-testid="vm-upstream"]')).toBeNull();
    // The member keeps its place and says why it takes no part (Q-UI-833); the section's head counts it.
    const placeholder = option(root, 'vm-members', 'upstream/npmjs');
    expect(text(placeholder)).toContain('Not switched on');
    expect(text(placeholder)).toContain('Skipped until an administrator of Quader switches it on.');
    expect(text(root.querySelector('[data-testid="vm-skipped"] span:last-child')!)).toBe('1 member takes no part: upstream/npmjs.');
  });

  it('R-UI-189 a switched-off and a retired member keep their places with their words; an active private one says who reads through it', async () => {
    const { root } = await renderNpm(['upstream/npmjs', 'npm-local', 'upstream/old-registry'], {
      upstream: (a) => a.set('npmjs', { state: 'switched-off' }),
    });
    expect(keys(root, 'vm-members')).toEqual(['upstream/npmjs', 'npm-local', 'upstream/old-registry']);
    expect(text(option(root, 'vm-members', 'upstream/npmjs'))).toContain('Skipped: an administrator of Quader switched it off.');
    expect(text(option(root, 'vm-members', 'upstream/old-registry'))).toContain('No longer offered');
    expect(text(root.querySelector('[data-testid="vm-effective"]')!)).toContain('Skipped');

    const active = await renderNpm(['upstream/npmjs'], { upstream: (a) => a.set('npmjs', { state: 'active', visibility: 'private' }) });
    expect(text(option(active.root, 'vm-members', 'upstream/npmjs'))).toContain(
      'Private: the readers of this virtual repository do not read through it unless a global policy names them.',
    );
    expect(active.root.querySelector('[data-testid="vm-skipped"]')).toBeNull();
  });

  it("R-UI-189 a project's Owner without the admin read learns each registry's exact state and level from the format's read", async () => {
    const { root, get } = await renderNpm(['upstream/npmjs'], {
      capabilities: [],
      upstream: (a) => a.set('npmjs', { state: 'switched-off' }),
    });
    const api = get(UpstreamApi) as FakeUpstreamApi;
    expect(api.calls).toContainEqual({ op: 'format', body: { format: 'npm' } });
    expect(text(option(root, 'vm-members', 'upstream/npmjs'))).toContain('Switched off');
    expect(text(option(root, 'vm-members', 'upstream/npmjs'))).toContain('Skipped: an administrator of Quader switched it off.');
  });

  it('R-UI-189 a reader who may not change the members, or whom the format\'s read refuses, is offered only a registry the list holds', async () => {
    // The list holds a registry only while it is on (Q-UI-2396): npmjs is on, ghcr is not listed.
    const readable = [repo('npm-all', 'virtual'), repo('npmjs', 'remote', {}, 'upstream')];
    const reader = await renderNpm(['upstream/npmjs'], { capabilities: [], canWrite: false, repositories: readable });
    expect((reader.get(UpstreamApi) as FakeUpstreamApi).calls.some((c) => c.op === 'format')).toBe(false);
    expect(option(reader.root, 'vm-members', 'upstream/npmjs').querySelector('[data-testid="vm-placeholder"]')).toBeNull();

    const refused = await renderNpm([], {
      capabilities: [],
      repositories: [repo('npm-all', 'virtual'), repo('npm-local', 'local')],
      upstream: (a) => (a.formatFailure = new ApiError(403, { code: 'forbidden', detail: 'The operation is not permitted.' }, 'rid')),
    });
    expect(refused.root.querySelector('[data-testid="vm-upstream"]')).toBeNull();
  });

  it('R-UI-189 Explain a path names a placeholder by its state, in the words of its badge', async () => {
    const { fixture, root, get } = await renderNpm(['npm-local', 'upstream/npmjs']);
    (get(RepositoriesApi) as FakeRepositoriesApi).resolutionFor = (ref, path) => ({
      repository: ref,
      descriptor: { path, kind: 'metadata', package: path },
      members: [
        { key: 'npm-local', class: 'local', decision: 'miss' },
        { key: 'upstream/npmjs', class: 'remote', decision: 'disabled', upstreamState: 'not-switched-on' },
      ],
      unreadableMembers: 0,
    });
    type(root.querySelector<HTMLInputElement>('input[name="samplePath"]')!, 'left-pad');
    await settle(fixture);
    button(root, 'Explain').click();
    await settle(fixture);
    const rows = [...root.querySelectorAll('[data-testid="vm-explanation"] tbody tr')].map((tr) => [...tr.children].map((c) => text(c)));
    expect(rows).toEqual([
      ['npm-local', 'Does not hold it'],
      ['upstream/npmjs', 'Not switched on, so not asked'],
    ]);
  });
});

describe('Virtual Debian repository member list (R-DEB-030, H-727)', () => {
  const HOUR = 60 * 60 * 1000;
  const debDoc = (members: string[]): Repository =>
    ({ key: 'apt', project: 'web', class: 'virtual', format: 'deb', layout: 'deb', virtual: { members, deployTarget: null, effectiveMembers: flat(members) } }) as unknown as Repository;

  async function renderDeb(index: (fake: FakeIndexStateApi) => void) {
    const r = await renderScreen(VirtualMembers, {
      inputs: { repo: debDoc(['deb-local', 'debian', 'debian-frozen']), canWrite: true, failure: null },
      setup: (get) => {
        (get(RepositoriesApi) as FakeRepositoriesApi).repositories = [
          repo('deb-local', 'local', { format: 'deb' }),
          repo('debian', 'remote', { format: 'deb' }),
          repo('debian-frozen', 'remote', { format: 'deb' }),
        ];
        index(get(IndexStateApi) as FakeIndexStateApi);
      },
    });
    await settle(r.fixture);
    return r;
  }

  const item = (root: ParentNode, key: string): HTMLElement => {
    const li = [...root.querySelectorAll<HTMLElement>('[data-testid="vm-effective"] li')].find((e) => e.firstElementChild?.textContent?.trim() === key);
    if (!li) throw new Error(`no member ${key} in the effective order`);
    return li;
  };

  it('R-DEB-030 each remote member shows the Date of the release the last build merged with its age; a local member shows none', async () => {
    const fresh = new Date(Date.now() - 3 * HOUR).toISOString();
    const old = new Date(Date.now() - 14 * 24 * HOUR).toISOString();
    const { root } = await renderDeb((fake) => {
      fake.index = {
        units: [
          {
            unit: 'stable',
            changeSeq: 0,
            publishedSeq: 0,
            generation: 4,
            state: 'current',
            deb: {
              components: [],
              memberReleases: [
                { member: 'debian', date: fresh },
                { member: 'debian-frozen', date: old },
              ],
            },
          },
        ],
      };
    });
    expect(item(root, 'deb-local').querySelector('[data-testid="vm-release"]')).toBeNull();

    const current = item(root, 'debian').querySelector('[data-testid="vm-release"]')!;
    expect(text(current)).toContain('Release date (stable):');
    expect(text(current)).toContain('3 hours ago');
    expect(current.querySelector('time')?.getAttribute('datetime')).toBe(fresh);

    const frozen = item(root, 'debian-frozen').querySelector('[data-testid="vm-release"]')!;
    expect(text(frozen)).toContain('2 weeks ago');
    expect(frozen.querySelector('time')?.getAttribute('datetime')).toBe(old);
    await expectAccessible(root);
  });

  it('R-DEB-030 a caller who may not read the indexes sees the members without dates and no failure', async () => {
    const { root } = await renderDeb((fake) => {
      fake.failure = new ApiError(403, { code: 'forbidden', detail: 'The operation is not permitted.' }, null);
    });
    expect(root.querySelectorAll('[data-testid="vm-effective"] li')).toHaveLength(3);
    expect(root.querySelector('[data-testid="vm-release"]')).toBeNull();
    expect(root.querySelector('[data-testid="error-notice"]')).toBeNull();
  });

  it('R-DEB-030 an npm virtual repository does not read the Debian index state', async () => {
    const r = await render({ members: ['npm-local'] });
    expect((r.get(IndexStateApi) as FakeIndexStateApi).calls).not.toContain('state');
  });
});
