import { describe, expect, it } from 'vitest';
import { PropertiesApi } from '../../api/properties-api';
import { ApiError } from '../../api/problem';
import { FakePropertiesApi, propertySet } from '../../api/testing/fakes-properties';
import { Confirm, ConfirmData } from '../../shared/confirm-dialog';
import { button, renderScreen, settle, text } from '../../testing/screen';
import { draftOf, draftProblems, inputOf } from './property-set-model';
import { PropertySetEditor } from './property-set-editor';
import { PropertySetsPage } from './property-sets-page';
import { RepositoryPropertySets } from './repository-property-sets';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakePropertiesApi => get(PropertiesApi) as FakePropertiesApi;

function input(root: ParentNode, selector: string, value: string): void {
  const el = root.querySelector<HTMLInputElement | HTMLTextAreaElement>(selector)!;
  el.value = value;
  el.dispatchEvent(new Event('input'));
}

function choose(root: ParentNode, selector: string, value: string): void {
  const el = root.querySelector<HTMLSelectElement>(selector)!;
  el.value = value;
  el.dispatchEvent(new Event('change'));
}

describe('The property sets of the admin area (R-STOR-021)', () => {
  it("R-STOR-021 lists every set with its keys and the number of repositories, and offers New property set to a writer", async () => {
    const { root } = await renderScreen(PropertySetsPage, {
      setup: (get) => fake(get).sets_.push(propertySet({ name: 'release', properties: [], repositories: ['a/b', 'c/d'] })),
    });
    const rows = [...root.querySelectorAll('tbody tr')].map((tr) => [...tr.querySelectorAll('th, td')].slice(0, 3).map((c) => text(c)));
    expect(rows).toEqual([
      ['build What the CI records about a build.', 'build.number qa.status targets', '1'],
      ['release What the CI records about a build.', '', '2'],
    ]);
    expect(text(root)).toContain('New property set');
    const reader = await renderScreen(PropertySetsPage, { capabilities: ['repositories:read-config'] });
    expect(text(reader.root)).not.toContain('New property set');
  });

  it('R-STOR-021 creates a set from its fields, a list of allowed values one per line, after it refused a set without a name', async () => {
    const { root, fixture, get } = await renderScreen(PropertySetEditor, {});
    button(root, 'Create property set').click();
    await settle(fixture);
    expect(text(root.querySelector('quader-error-summary')!)).toContain('Enter a name of letters, digits, dots, hyphens and underscores, at most 64.');
    expect(fake(get).calls.filter((c) => c.op === 'create')).toEqual([]);
    input(root, 'input[name="name"]', 'release');
    button(root, /Add property/).click();
    await settle(fixture);
    input(root, '.def input[id^="propset-key-input-"]', 'release.channel');
    choose(root, '.def select[id^="propset-type-"]', 'single');
    await settle(fixture);
    input(root, '.def textarea', 'stable\nbeta\n\nbeta');
    await settle(fixture);
    choose(root, '.def select[id^="propset-default-"]', 'stable');
    input(root, '#propset-assign', 'web-frontend/assets');
    await settle(fixture);
    button(root, 'Add repository').click();
    await settle(fixture);
    button(root, 'Create property set').click();
    await settle(fixture);
    expect(fake(get).calls.find((c) => c.op === 'create')?.body).toEqual({
      name: 'release',
      description: '',
      properties: [{ property: 'release.channel', valueType: 'single', defaultValue: 'stable', allowedValues: ['stable', 'beta'] }],
      repositories: ['web-frontend/assets'],
    });
  });

  it('R-STOR-021 shows the refusal of a delete of a set that repositories still offer, whole', async () => {
    const asked: ConfirmData[] = [];
    const { root, fixture, get } = await renderScreen(PropertySetEditor, {
      inputs: { name: 'build' },
      providers: [{ provide: Confirm, useValue: { ask: async (d: ConfirmData) => (asked.push(d), { checked: false }) } }],
    });
    fake(get).failure = new ApiError(409, { code: 'property_set_in_use', detail: 'The property set is assigned to web-frontend/assets.' }, 'req-9');
    button(root, 'Delete').click();
    await settle(fixture);
    expect(asked[0]?.title).toBe('Delete the property set build?');
    expect(text(root)).toContain('The property set is assigned to web-frontend/assets.');
  });

  it('R-STOR-021 keeps a default that is not an allowed value out of the input and refuses a list type without values', () => {
    let id = 1;
    const d = draftOf(propertySet(), () => id++);
    const changed = { ...d, definitions: d.definitions.map((x) => (x.property === 'qa.status' ? { ...x, defaultValue: 'gone' } : x)) };
    expect(inputOf(changed).properties[1]).toEqual({ property: 'qa.status', valueType: 'single', defaultValue: null, allowedValues: ['pending', 'passed', 'failed'] });
    const empty = { ...d, definitions: [{ ...d.definitions[2]!, allowed: '\n' }] };
    expect(draftProblems(empty, ['quader.'], false).map((p) => p.kind)).toEqual(['allowed-empty']);
    expect(draftProblems({ ...d, definitions: [{ ...d.definitions[0]!, property: 'quader.origin' }] }, ['quader.'], false).map((p) => p.kind)).toEqual(['key-reserved']);
    // A choice is drawn as plain text, where no mark can stand: a value with a direction mark is none.
    expect(draftProblems({ ...d, definitions: [{ ...d.definitions[1]!, allowed: 'passed\nfai\u202eled' }] }, ['quader.'], false)).toEqual([
      { field: `allowed/${d.definitions[1]!.id}`, kind: 'value-direction' },
    ]);
  });
});

describe("A repository's property sets in its settings (R-STOR-021)", () => {
  it('R-STOR-021 ticks the sets of the repository among every set and saves the choice', async () => {
    const { root, fixture, get } = await renderScreen(RepositoryPropertySets, {
      inputs: { repository: 'web-frontend/npm-internal', canChange: true },
      setup: (g) => fake(g).sets_.push(propertySet({ name: 'release', repositories: [] })),
    });
    root.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
    await settle(fixture);
    const boxes = [...root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')];
    expect(boxes.map((b) => b.checked)).toEqual([false, false]);
    boxes[1]!.click();
    await settle(fixture);
    button(root, /Save changes/).click();
    await settle(fixture);
    expect(fake(get).calls.find((c) => c.op === 'setRepositorySets')?.body).toEqual(['release']);
  });

  it('R-STOR-021 offers every set to who may change the choice without a right on the installation, and never asks for the sets\' repositories', async () => {
    const { root, fixture, get } = await renderScreen(RepositoryPropertySets, {
      inputs: { repository: 'web-frontend/assets', canChange: true },
      capabilities: [],
      setup: (g) => fake(g).sets_.push(propertySet({ name: 'release', repositories: [] })),
    });
    root.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
    await settle(fixture);
    expect([...root.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].map((b) => b.checked)).toEqual([true, false]);
    expect(root.querySelector('[data-testid="repo-propsets-assigned-only"]')).toBeNull();
    const ops = fake(get).calls.map((c) => c.op);
    expect(ops).toContain('availableSets');
    expect(ops).not.toContain('sets');
  });

  it('R-STOR-021 lists only the assigned sets to a reader who may not change them', async () => {
    const { root, fixture } = await renderScreen(RepositoryPropertySets, {
      inputs: { repository: 'web-frontend/assets', canChange: false },
      capabilities: [],
      setup: (g) => fake(g).sets_.push(propertySet({ name: 'release', repositories: [] })),
    });
    root.querySelector<HTMLButtonElement>('quader-disclosure button[aria-expanded]')!.click();
    await settle(fixture);
    expect(root.querySelectorAll('input[type="checkbox"]').length).toBe(1);
    expect(root.querySelector('[data-testid="repo-propsets-assigned-only"]')).not.toBeNull();
  });
});
