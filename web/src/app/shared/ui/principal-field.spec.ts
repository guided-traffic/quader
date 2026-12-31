import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ProjectsApi } from '../../api/projects-api';
import { ApiError } from '../../api/problem';
import { SearchApi } from '../../api/search-api';
import { provideFakeApis } from '../../api/testing/fakes';
import { FakeProjectsApi } from '../../api/testing/fakes-projects';
import { FakeSearchApi } from '../../api/testing/fakes-search';
import { answerOf, expectAccessible, principalSearchAnswered, settle, text, typeInto, waitUntil } from '../../testing/screen';
import { PRINCIPAL_DEBOUNCE_MS, PrincipalChoice, PrincipalField, PrincipalKind, PrincipalSource, choiceFromRef } from './principal-field';

@Component({
  imports: [PrincipalField],
  template: `
    <form>
      <quader-principal-field
        label="Bind to"
        name="who"
        hint="Type a name."
        [kinds]="kinds()"
        [multiple]="multiple()"
        [project]="project()"
        [accounts]="accounts()"
        [exclude]="exclude()"
        [localAdministrator]="localAdministrator()"
        [source]="source()"
        [help]="help()"
        [(value)]="value"
        (picked)="picked.set($event)"
        [refusal]="refusal()"
        pointer="/groups"
      />
    </form>
  `,
})
class Host {
  readonly source = signal<PrincipalSource>('lookup');
  readonly help = signal('');
  readonly kinds = signal<readonly PrincipalKind[]>(['user', 'group']);
  readonly multiple = signal(false);
  readonly project = signal<string | null>(null);
  readonly accounts = signal<'instance' | 'all'>('instance');
  readonly exclude = signal<readonly string[]>([]);
  readonly localAdministrator = signal(true);
  readonly value = signal<readonly string[]>([]);
  readonly picked = signal<PrincipalChoice | null>(null);
  readonly refusal = signal<ApiError | null>(null);
}

async function render(setup: (h: Host) => void = () => undefined) {
  TestBed.resetTestingModule();
  await TestBed.configureTestingModule({ imports: [Host], providers: provideFakeApis() }).compileComponents();
  const fixture = TestBed.createComponent(Host);
  setup(fixture.componentInstance);
  await settle(fixture);
  const root = fixture.nativeElement as HTMLElement;
  const input = (): HTMLInputElement => root.querySelector('input[role="combobox"]') as HTMLInputElement;
  const options = (): HTMLElement[] => [...root.querySelectorAll<HTMLElement>('[role="option"]')];
  const key = async (k: string, init: KeyboardEventInit = {}): Promise<KeyboardEvent> => {
    const event = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...init });
    input().dispatchEvent(event);
    await settle(fixture);
    return event;
  };
  const search = TestBed.inject(SearchApi) as FakeSearchApi;
  const projects = TestBed.inject(ProjectsApi) as FakeProjectsApi;
  return { fixture, root, host: fixture.componentInstance, input, options, key, search, projects };
}

describe('The principal field (R-UI-150)', () => {
  it('R-UI-150 searches from the second character after a pause and lists each match with its avatar, its name and its username', async () => {
    const { fixture, root, input, options, search } = await render();
    // A full pause on the test's clock: nothing is searched below the second character.
    await answerOf(fixture, () => typeInto(root, 'Bind to', 's'), PRINCIPAL_DEBOUNCE_MS);
    expect(search.requests).toHaveLength(0);
    expect(input().getAttribute('aria-expanded')).toBe('false');

    typeInto(root, 'Bind to', 'sa');
    await settle(fixture);
    // until the answer the list says it is busy (aria-busy), which is what a test waits for instead of a time
    expect(root.querySelector('[role="listbox"]')!.getAttribute('aria-busy')).toBe('true');
    await waitUntil(fixture, principalSearchAnswered, 'the answer for "sa"');
    expect(root.querySelector('[role="listbox"]')!.getAttribute('aria-busy')).toBeNull();
    expect(search.requests).toHaveLength(1);
    expect(search.requests[0]).toMatchObject({ q: 'sa', kinds: ['user', 'group'], limit: 10 });
    expect(input().getAttribute('aria-expanded')).toBe('true');
    expect(input().getAttribute('aria-controls')).toBe(root.querySelector('[role="listbox"]')!.id);
    const [sam] = options();
    expect(text(sam!)).toContain('Sam Reader');
    expect(text(sam!)).toContain('@sam');
    // A name longer than the list is cut with an ellipsis: its title offers it whole (R-UI-171).
    expect(sam!.querySelector('.primary')?.getAttribute('title')).toBe('Sam Reader');
    expect(sam!.querySelector('.secondary')?.getAttribute('title')).toBe(text(sam!.querySelector('.secondary')!));
    expect(sam!.querySelector('quader-avatar')).not.toBeNull();
    await expectAccessible(root);
  });

  it('R-UI-150 R-API-011 a longer text is cut to the 100 characters its lookups take, and the hint in the list describes the field', async () => {
    const { fixture, root, input, search } = await render();
    await answerOf(fixture, () => typeInto(root, 'Bind to', 'n'.repeat(120)), PRINCIPAL_DEBOUNCE_MS);
    expect(input().value).toHaveLength(100);
    expect(search.requests.map((r) => r.q)).toEqual(['n'.repeat(100)]);
    const described = input().getAttribute('aria-describedby')!.split(' ').map((id) => text(root.querySelector(`#${id}`)!));
    expect(described.some((d) => d.includes('cut to 100'))).toBe(true);
    await expectAccessible(root);
  });

  it('R-UI-150 a group shows its icon and the word Group; a disabled user is not offered', async () => {
    const { fixture, root, options, search } = await render();
    search.users = [
      { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a20', username: 'web-gone', displayName: null, origin: 'jit', disabled: true, avatarUrl: null },
    ];
    typeInto(root, 'Bind to', 'web');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(options()).toHaveLength(1);
    expect(options()[0]!.querySelector('.material-icons')?.textContent).toBe('groups');
    expect(text(options()[0]!)).toContain('web-leads');
    expect(text(options()[0]!)).toContain('Group');
  });

  it('R-UI-150 the local administrator is offered, but not where the server never accepts it: not listed, not counted, and Enter takes the other', async () => {
    const people = [
      { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a21', username: 'admin', displayName: null, origin: 'system' as const, disabled: false, avatarUrl: null },
      { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a22', username: 'adele', displayName: 'Adele Moss', origin: 'jit' as const, disabled: false, avatarUrl: null },
    ];
    for (const offered of [true, false]) {
      const { fixture, root, host, key, options, search } = await render((h) => {
        h.kinds.set(['user']);
        h.localAdministrator.set(offered);
      });
      search.users = people;
      typeInto(root, 'Bind to', 'ad');
      await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
      expect(options().map((o) => text(o).includes('@adele'))).toEqual(offered ? [false, true] : [true]);
      expect(text(root.querySelector('[role="status"]')!)).toBe(offered ? '2 matches.' : '1 match.');
      await key('Enter');
      expect(host.value()).toEqual(offered ? [] : ['user:adele']);
    }
  });

  it('R-UI-150 the arrows move the active match, Enter takes it as the value, Escape closes the list and then empties the text', async () => {
    const { fixture, root, host, input, options, key } = await render();
    typeInto(root, 'Bind to', 'a');
    typeInto(root, 'Bind to', 'ada');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(options()).toHaveLength(1);
    await key('ArrowDown');
    expect(input().getAttribute('aria-activedescendant')).toBe(options()[0]!.id);
    expect(options()[0]!.getAttribute('aria-selected')).toBe('true');
    const enter = await key('Enter');
    expect(enter.defaultPrevented).toBe(true);
    expect(host.value()).toEqual(['user:ada']);
    expect(host.picked()?.name).toBe('ada');
    // One choice: the chip takes the input's place, with a button that removes it.
    expect(input()).toBeNull();
    const remove = root.querySelector<HTMLButtonElement>('.chip-remove')!;
    expect(remove.getAttribute('aria-label')).toBe('Remove ada');
    remove.click();
    await settle(fixture);
    expect(host.value()).toEqual([]);

    typeInto(root, 'Bind to', 'sam');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    await key('Escape');
    expect(input().getAttribute('aria-expanded')).toBe('false');
    expect(input().value).toBe('sam');
    await key('Escape');
    expect(input().value).toBe('');
  });

  it('R-UI-150 many choices are chips; a chosen one is not offered again; Backspace on an empty text removes the last', async () => {
    const { fixture, root, host, options, key } = await render((h) => {
      h.multiple.set(true);
      h.value.set(['group:web-leads']);
    });
    expect(text(root.querySelector('.chips')!)).toContain('web-leads');
    typeInto(root, 'Bind to', 'sa');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    options()[0]!.click();
    await settle(fixture);
    expect(host.value()).toEqual(['group:web-leads', 'user:sam']);
    typeInto(root, 'Bind to', 'we');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(options()).toHaveLength(0);
    expect(text(root)).toContain('Nobody matches “we”');
    typeInto(root, 'Bind to', '');
    await settle(fixture);
    await key('Backspace');
    expect(host.value()).toEqual(['group:web-leads']);
  });

  it('R-UI-044 a chip removed by a click or by Backspace settles the refusal at the field, as a typed edit does', async () => {
    const { fixture, root, host, key } = await render((h) => {
      h.multiple.set(true);
      h.value.set(['group:web-leads', 'group:ops']);
    });
    const error = (): string | null => root.querySelector('.field-error')?.textContent?.trim() ?? null;
    const refuse = async (): Promise<ApiError> => {
      const e = new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/groups/1', code: 'invalid_value', reason: 'refused', problem: 'unknown_group' }] }, 'r');
      host.refusal.set(e);
      await settle(fixture);
      return e;
    };
    const first = await refuse();
    expect(error()).not.toBeNull();
    (root.querySelectorAll<HTMLButtonElement>('.chip-remove')[1]!).click();
    await settle(fixture);
    expect(first.settled('/groups')).toBe(true);
    expect(error()).toBeNull();
    const second = await refuse();
    expect(error()).not.toBeNull();
    await key('Backspace');
    expect(second.settled('/groups')).toBe(true);
    expect(error()).toBeNull();
  });

  it('R-UI-150 says when nothing matches, and that a person is found after the first sign-in', async () => {
    const { fixture, root } = await render();
    typeInto(root, 'Bind to', 'zz');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(text(root)).toContain('Nobody matches “zz”. A person can be found after their first sign-in.');
  });

  it('R-UI-150 says when the search failed, and keeps no stale match', async () => {
    const { fixture, root, options, search } = await render();
    search.failure = new ApiError(403, { status: 403, code: 'forbidden' }, null);
    typeInto(root, 'Bind to', 'sam');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(options()).toHaveLength(0);
    expect(text(root)).toContain('The search failed.');
  });

  it('R-UI-150 R-API-077 inside a project the project lookup answers, with the kinds of the field', async () => {
    const { fixture, root, options, search, projects } = await render((h) => {
      h.project.set('web');
      h.kinds.set(['user', 'service_account']);
    });
    typeInto(root, 'Bind to', 'de');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(search.requests).toHaveLength(0);
    expect(projects.lookups.at(-1)).toEqual({ key: 'web', q: 'de', kinds: ['user', 'service_account'] });
    expect(options()).toHaveLength(1);
    expect(text(options()[0]!)).toContain('web/deploy');
    expect(text(options()[0]!)).toContain('Service account of web');
  });

  it('R-UI-150 the admin area offers the instance-wide service accounts, and every account where a filter asks for all', async () => {
    const instance = await render((h) => h.kinds.set(['service_account']));
    typeInto(instance.root, 'Bind to', 'bot');
    await waitUntil(instance.fixture, principalSearchAnswered, 'the answer of the search');
    expect(instance.options().map((o) => text(o))).toEqual([expect.stringContaining('ci-bot')]);
    typeInto(instance.root, 'Bind to', 'deploy');
    await waitUntil(instance.fixture, principalSearchAnswered, 'the answer of the search');
    expect(instance.options()).toHaveLength(0);

    const all = await render((h) => {
      h.kinds.set(['service_account']);
      h.accounts.set('all');
    });
    typeInto(all.root, 'Bind to', 'deploy');
    await waitUntil(all.fixture, principalSearchAnswered, 'the answer of the search');
    expect(all.options()).toHaveLength(1);
  });

  it('R-UI-150 a member that is taken already is not offered (exclude)', async () => {
    const { fixture, root, options } = await render((h) => h.exclude.set(['user:sam']));
    typeInto(root, 'Bind to', 'sa');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(options()).toHaveLength(0);
  });

  describe('the active match when a newer answer replaces the list (R-UI-150)', () => {
    const PEOPLE = [
      { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a30', username: 'sam', displayName: 'Sam Reader', origin: 'jit' as const, disabled: false, avatarUrl: null },
      { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a31', username: 'sara', displayName: null, origin: 'jit' as const, disabled: false, avatarUrl: null },
      { id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a32', username: 'sasha', displayName: null, origin: 'jit' as const, disabled: false, avatarUrl: null },
    ];

    /** The matches of `sa`; then `sas` is typed and its answer held, so the person walks the list of `sa` meanwhile. */
    async function walking() {
      const r = await render();
      r.search.users = PEOPLE;
      typeInto(r.root, 'Bind to', 'sa');
      await waitUntil(r.fixture, principalSearchAnswered, 'the answer for "sa"');
      expect(r.options().map((o) => text(o))).toEqual([
        expect.stringContaining('@sam'),
        expect.stringContaining('@sara'),
        expect.stringContaining('@sasha'),
      ]);
      r.search.hold = true;
      typeInto(r.root, 'Bind to', 'sas');
      // the answer is held: what the test waits for is that its request went out
      await waitUntil(r.fixture, () => r.search.requests.at(-1)?.q === 'sas', 'the request for "sas"');
      const answer = async (): Promise<void> => {
        r.search.hold = false;
        r.search.release();
        await settle(r.fixture);
      };
      const active = (): string | null => {
        const id = r.input().getAttribute('aria-activedescendant');
        return id === null ? null : text(r.root.querySelector(`[id="${id}"]`)!);
      };
      return { ...r, answer, active };
    }

    it('R-UI-150 the match walked to stays active under the same id; the pointer resting over the moved list takes nothing', async () => {
      const r = await walking();
      r.options()[2]!.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, screenX: 20, screenY: 90 }));
      await settle(r.fixture);
      expect(r.active()).toContain('@sasha');
      const before = r.input().getAttribute('aria-activedescendant');
      await r.answer();
      expect(r.options()).toHaveLength(1);
      // The browser reports the list moving under the resting pointer as a move at the same place.
      r.options()[0]!.dispatchEvent(new MouseEvent('mousemove', { bubbles: true, screenX: 20, screenY: 90 }));
      await settle(r.fixture);
      expect(r.input().getAttribute('aria-activedescendant')).toBe(before);
      expect(r.active()).toContain('@sasha');
      // A held Enter acts once: its repeat takes nothing and submits nothing; the press takes the active match.
      const repeat = await r.key('Enter', { repeat: true });
      expect(repeat.defaultPrevented).toBe(true);
      expect(r.host.value()).toEqual([]);
      await r.key('Enter');
      expect(r.host.value()).toEqual(['user:sasha']);
    });

    it('R-UI-150 a new list without the match leaves none active; Enter then does what it does without one', async () => {
      const r = await walking();
      await r.key('ArrowDown');
      await r.key('ArrowDown');
      expect(r.active()).toContain('@sara');
      await r.answer();
      expect(r.options().map((o) => text(o))).toEqual([expect.stringContaining('@sasha')]);
      expect(r.input().getAttribute('aria-activedescendant')).toBeNull();
      expect(r.options()[0]!.getAttribute('aria-selected')).toBe('false');
      // Without an active match, Enter takes the only match the list shows (R-UI-150).
      await r.key('Enter');
      expect(r.host.value()).toEqual(['user:sasha']);
    });
  });

  it('R-UI-150 R-API-062 Enter never takes a name that is only like the text; the arrows still reach it', async () => {
    const { fixture, root, host, options, key, search } = await render();
    search.users = [{ id: '0192f0c4-7a7e-7b51-9b1e-2f0d6c9e1a30', username: 'martin', displayName: 'Martin Weber', origin: 'jit', disabled: false, avatarUrl: null }];
    typeInto(root, 'Bind to', 'matin');
    await waitUntil(fixture, principalSearchAnswered, 'the answer of the search');
    expect(options().map((o) => text(o))).toEqual([expect.stringContaining('@martin')]);
    // The form around the field is not submitted either.
    expect((await key('Enter')).defaultPrevented).toBe(true);
    expect(host.value()).toEqual([]);
    await key('ArrowDown');
    await key('Enter');
    expect(host.value()).toEqual(['user:martin']);
  });

  it('R-UI-150 a stored reference reads as its kind and name', () => {
    expect(choiceFromRef('sa:web/deploy')).toMatchObject({ kind: 'service_account', name: 'web/deploy', project: 'web' });
    expect(choiceFromRef('group:web-leads')).toMatchObject({ kind: 'group', name: 'web-leads' });
    expect(choiceFromRef('user:alice')).toMatchObject({ kind: 'user', name: 'alice' });
    expect(choiceFromRef('ci:gitlab/release')).toMatchObject({ kind: 'other', name: 'ci:gitlab/release' });
    // Where the field names CI mappings, a project's mapping reads as one; a CI repository identity stays a CI identity (Q-UI-1731).
    expect(choiceFromRef('ci:gitlab-com/web/release', true)).toMatchObject({ kind: 'ci_mapping', name: 'release', detail: 'gitlab-com' });
    expect(choiceFromRef('ci:gitlab-com:repo:4711', true)).toMatchObject({ kind: 'other' });
  });

  it('R-UI-150 a field over the members of a project asks the server for them, and neither the lookup nor the suggestions', async () => {
    const r = await render((h) => {
      h.project.set('web');
      h.source.set('members');
    });
    const person = (name: string, displayName: string) => ({ project: 'web', principal: `user:${name}`, kind: 'user' as const, name, displayName, id: `id-${name}`, role: 'reader' as const });
    r.projects.memberLists['web'] = [person('alice', 'Alice Archer'), ...Array.from({ length: 21 }, (_, i) => person(`dev${i}`, `Developer ${i}`))];
    typeInto(r.root, 'Bind to', 'arch');
    await waitUntil(r.fixture, principalSearchAnswered, 'the answer for "arch"');
    expect(r.options().map((o) => text(o))).toEqual([expect.stringMatching(/^Alice Archer\s*@alice$/)]);
    typeInto(r.root, 'Bind to', 'dev');
    await waitUntil(r.fixture, () => r.options().length === 20, 'the first twenty developers');
    expect(text(r.root)).toContain('More match. Type more of the name.');
    typeInto(r.root, 'Bind to', 'zz');
    await waitUntil(r.fixture, () => text(r.root).includes('No member of the project matches “zz”.'), 'the answer for "zz"');
    expect(r.projects.memberSearches).toEqual(['web arch 20', 'web dev 20', 'web zz 20']);
    expect(r.projects.lookups).toEqual([]);
    expect(r.search.requests).toEqual([]);
  });

  it('R-UI-015 a field of repositories lists the readable ones that match, each with its format, and holds their names as references', async () => {
    const r = await render((h) => {
      h.kinds.set(['repository']);
      h.multiple.set(true);
      h.value.set(['repository:web/gone']);
    });
    expect(text(r.root.querySelector('.chip')!)).toContain('web/gone');
    const first = r.search.repositories[0]!;
    const name = `${first.project}/${first.key}`;
    typeInto(r.root, 'Bind to', name);
    await waitUntil(r.fixture, principalSearchAnswered, 'the answer for the name');
    expect(r.search.requests.at(-1)).toEqual(expect.objectContaining({ q: name, kinds: ['repository'], limit: 7 }));
    expect(text(r.options()[0]!)).toContain(name);
    expect(r.options()[0]!.querySelector('quader-format-icon')).not.toBeNull();
    r.options()[0]!.click();
    await settle(r.fixture);
    expect(r.host.value()).toEqual(['repository:web/gone', `repository:${name}`]);
    typeInto(r.root, 'Bind to', 'zzqq');
    await waitUntil(r.fixture, () => text(r.root).includes('Nothing matches “zzqq”.'), 'the answer for "zzqq"');
    await expectAccessible(r.root);
  });

  it('R-UI-267 the field takes a help sign after its label', async () => {
    const r = await render((h) => h.help.set('Only these may publish.'));
    expect(r.root.querySelector('quader-help button')!.getAttribute('aria-label')).toContain('Bind to');
  });
});
