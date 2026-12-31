import { afterEach, describe, expect, it } from 'vitest';
import { ApiError } from '../../api/problem';
import { PropertiesApi } from '../../api/properties-api';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakePropertiesApi } from '../../api/testing/fakes-properties';
import { button, renderScreen, settle, text } from '../../testing/screen';
import { ItemPropertiesBlock } from './item-properties';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const fake = (get: Get): FakePropertiesApi => get(PropertiesApi) as FakePropertiesApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;
const dialog = (): HTMLElement => overlay().querySelector('quader-properties-dialog') as HTMLElement;

/** The terms and values of a list of facts, each value's parts apart. */
const facts = (root: HTMLElement, id: string): string[][] =>
  [...root.querySelectorAll(`[data-testid="${id}"] dt`)].map((dt) => [
    text(dt),
    [...(dt.nextElementSibling?.querySelectorAll('code') ?? [])].map((c) => text(c)).join(' '),
  ]);

const FILE = { repository: 'web-frontend/assets', path: 'fonts/inter-4.1.zip' };

async function render(options: { inputs?: Record<string, unknown>; setup?: (api: FakePropertiesApi, get: Get) => void } = {}) {
  return renderScreen(ItemPropertiesBlock, {
    inputs: { ...FILE, ...options.inputs },
    setup: (get) => {
      fake(get).items.set(`${FILE.repository}\n${FILE.path}`, { 'build.number': ['17'], targets: ['darwin', 'linux'], 'npm.shasum': ['ab12'] });
      options.setup?.(fake(get), get);
    },
  });
}

afterEach(() => {
  for (const d of document.querySelectorAll('.cdk-overlay-container > *')) d.remove();
});

describe('The properties of a file, a folder and a version (R-STOR-020)', () => {
  it("R-STOR-020 shows the item's own keys with their values and a format's keys read only under Set by Quader", async () => {
    const { root } = await render();
    expect(facts(root, 'props-own')).toEqual([['build.number', '17'], ['targets', 'darwin linux']]);
    expect(facts(root, 'props-reserved')).toEqual([['npm.shasum', 'ab12']]);
    expect(text(root)).toContain('Set by Quader');
    expect(root.querySelector('[data-testid="props-edit"]')).not.toBeNull();
  });

  it('R-STOR-020 a value with a direction mark shows it as a mark, a person’s and a format’s; the editor says that it is kept', async () => {
    const { root, fixture } = await render({
      setup: (api) => {
        api.items.set(`${FILE.repository}\n${FILE.path}`, { note: ['a\u202eb'], targets: ['li\u200fnux'], 'npm.summary': ['x\u200ey'] });
        api.sets_ = api.sets_.map((s) => ({ ...s, repositories: [FILE.repository] }));
      },
    });
    expect(facts(root, 'props-own')).toEqual([['note', 'aRLOb'], ['targets', 'liRLMnux']]);
    expect(facts(root, 'props-reserved')).toEqual([['npm.summary', 'xLRMy']]);
    button(root, /Edit properties/).click();
    await settle(fixture);
    const note = dialog().querySelector<HTMLElement>('[data-key="note"] .props-direction')!;
    expect(text(note)).toBe('This value holds a character that changes the direction of the text: RLO (U+202E). It is kept.');
    const field = dialog().querySelector<HTMLInputElement>('[data-key="note"] input')!;
    expect(field.value).toBe('a\u202eb');
    expect(field.getAttribute('aria-describedby')).toBe(note.id);
    // A stored value the set does not allow stands among its choices, in the order of its characters.
    expect(text(dialog().querySelector('[data-key="targets"]')!)).toContain('li[RLM]nux');
    expect(button(dialog(), 'Save properties').disabled).toBe(true);
  });

  it("R-STOR-020 a version's block leaves out the keys that describe its lead file alone; the file's own block shows them", async () => {
    // A provider version of two platforms: its lead zip carries its platform and h1: hash, which are not the version's (Q-UI-2065).
    const zip = { repository: 'platform/terraform', path: 'providers/acme/dns/1.4.0/terraform-provider-dns_1.4.0_darwin_arm64.zip' };
    const lead = {
      'terraform.kind': ['provider'],
      'terraform.namespace': ['acme'],
      'terraform.type': ['dns'],
      'terraform.os': ['darwin'],
      'terraform.arch': ['arm64'],
      'terraform.h1': ['h1:Ab3+placeholder='],
      'qa.status': ['passed'],
    };
    const setup = (api: FakePropertiesApi): void => void api.items.set(`${zip.repository}\n${zip.path}`, lead);
    const version = await render({ inputs: { ...zip, version: true }, setup });
    expect(facts(version.root, 'props-own')).toEqual([['qa.status', 'passed']]);
    expect(facts(version.root, 'props-reserved').map(([key]) => key)).toEqual(['terraform.kind', 'terraform.namespace', 'terraform.type']);
    const file = await render({ inputs: zip, setup });
    expect(facts(file.root, 'props-reserved').map(([key]) => key).sort()).toEqual([
      'terraform.arch',
      'terraform.h1',
      'terraform.kind',
      'terraform.namespace',
      'terraform.os',
      'terraform.type',
    ]);
  });

  it('R-STOR-020 reads nothing while its section is closed and offers no edit without the permission annotate', async () => {
    const closed = await render({ inputs: { shown: false } });
    expect(fake(closed.get).calls.filter((c) => c.op === 'read')).toEqual([]);
    const reader = await render({ setup: (_, get) => ((get(SessionApi) as FakeSessionApi).allow = (c) => c.action !== 'annotate') });
    expect(reader.root.querySelector('[data-testid="props-own"]')).not.toBeNull();
    expect(reader.root.querySelector('[data-testid="props-edit"]')).toBeNull();
  });

  it('R-STOR-020 reads a version through its virtual repository where the holder refuses, names the member and offers no edit', async () => {
    const { root } = await render({
      inputs: { repository: 'web-frontend/npm-internal', path: 'acme-ui/-/acme-ui-1.4.0.tgz', through: ['web-frontend/npm'] },
      setup: (api) => {
        api.missing.add('web-frontend/npm-internal\nacme-ui/-/acme-ui-1.4.0.tgz');
        api.virtual.set('web-frontend/npm', 'web-frontend/npm-cache');
        api.items.set('web-frontend/npm-cache\nacme-ui/-/acme-ui-1.4.0.tgz', { 'qa.status': ['passed'] });
      },
    });
    expect(text(root.querySelector('[data-testid="props-from"]')!)).toContain('From web-frontend/npm-cache: read only here, change them in that repository.');
    expect(root.querySelector('[data-testid="props-edit"]')).toBeNull();
  });

  it('R-STOR-021 edits the values, takes a key of a set with its default and saves one merge patch of what changed', async () => {
    const { root, fixture, get } = await render({ setup: (api) => (api.sets_ = api.sets_.map((s) => ({ ...s, repositories: [FILE.repository] }))) });
    button(root, /Edit properties/).click();
    await settle(fixture);
    const d = dialog();
    expect([...d.querySelectorAll('.props-suggest-key code')].map((c) => text(c))).toEqual(['qa.status']);
    button(d, /qa\.status/).click();
    await settle(fixture);
    const select = d.querySelector<HTMLSelectElement>('[data-key="qa.status"] select')!;
    expect(select.value).toBe('pending');
    select.value = 'passed';
    select.dispatchEvent(new Event('change'));
    // targets is a set's key of several values: its row is the set's boxes.
    const windows = [...d.querySelectorAll<HTMLInputElement>('[data-key="targets"] input[type="checkbox"]')][2]!;
    windows.click();
    await settle(fixture);
    button(d, 'Save properties').click();
    await settle(fixture);
    expect(fake(get).calls.find((c) => c.op === 'change')).toEqual({
      op: 'change',
      repository: FILE.repository,
      path: FILE.path,
      body: { targets: ['darwin', 'linux', 'windows'], 'qa.status': ['passed'] },
      recursive: false,
    });
    expect(facts(root, 'props-own')).toContainEqual(['qa.status', 'passed']);
  });

  it('R-STOR-020 refuses a reserved key in the editor before the server and keeps the refusal of the server in the dialog', async () => {
    const { root, fixture, get } = await render();
    button(root, /Edit properties/).click();
    await settle(fixture);
    const d = dialog();
    button(d, /Add property/).click();
    await settle(fixture);
    const key = d.querySelector<HTMLInputElement>('.props-key-input')!;
    key.value = 'npm.deprecated';
    key.dispatchEvent(new Event('input'));
    const value = [...d.querySelectorAll<HTMLInputElement>('.props-value-input')].at(-1)!;
    value.value = 'x';
    value.dispatchEvent(new Event('input'));
    await settle(fixture);
    expect(text(d.querySelector('[data-testid="props-key-error"]')!)).toBe('Keys below npm. are set by Quader.');
    expect(button(d, 'Save properties').disabled).toBe(true);
    key.value = 'review';
    key.dispatchEvent(new Event('input'));
    await settle(fixture);
    fake(get).failure = new ApiError(422, { code: 'property_values_exceeded', detail: 'The item holds more than 1,000 values.' }, 'req-1');
    button(d, 'Save properties').click();
    await settle(fixture);
    expect(text(d)).toContain('The item holds more than 1,000 values.');
  });

  it('R-STOR-020 a stored key that a person may no longer write stands among the own keys and keeps nobody from saving another', async () => {
    const { root, fixture, get } = await render({
      setup: (api) => void api.items.set(`${FILE.repository}\n${FILE.path}`, { 'Npm.deprecated': ['x'], 'npm.shasum': ['ab12'], 'build.number': ['17'] }),
    });
    expect(facts(root, 'props-own').map(([key]) => key)).toEqual(['Npm.deprecated', 'build.number']);
    expect(facts(root, 'props-reserved').map(([key]) => key)).toEqual(['npm.shasum']);
    button(root, /Edit properties/).click();
    await settle(fixture);
    const d = dialog();
    expect(d.querySelector('[data-testid="props-key-error"]')).toBeNull();
    const value = d.querySelector<HTMLInputElement>('[data-key="build.number"] .props-value-input')!;
    value.value = '18';
    value.dispatchEvent(new Event('input'));
    await settle(fixture);
    button(d, 'Save properties').click();
    await settle(fixture);
    expect(fake(get).calls.find((c) => c.op === 'change')?.body).toEqual({ 'build.number': ['18'] });
  });

  it("R-STOR-020 changes a folder and everything below it when the folder's box is ticked", async () => {
    const { root, fixture, get } = await render({ inputs: { path: 'fonts', folder: true } });
    expect(text(root)).toContain('This folder has no properties.');
    button(root, /Edit properties/).click();
    await settle(fixture);
    const d = dialog();
    button(d, /Add property/).click();
    await settle(fixture);
    const key = d.querySelector<HTMLInputElement>('.props-key-input')!;
    key.value = 'release';
    key.dispatchEvent(new Event('input'));
    const value = d.querySelector<HTMLInputElement>('.props-value-input')!;
    value.value = '2026.12';
    value.dispatchEvent(new Event('input'));
    d.querySelector<HTMLInputElement>('.props-recursive input[type="checkbox"]')!.click();
    await settle(fixture);
    button(d, 'Save properties').click();
    await settle(fixture);
    expect(fake(get).calls.find((c) => c.op === 'change')).toMatchObject({ path: 'fonts', body: { release: ['2026.12'] }, recursive: true });
  });

  it('R-STOR-020 says how many files and folders the change reaches once the box is ticked, and saves none past the bound', async () => {
    const { root, fixture, get } = await render({ inputs: { path: 'fonts', folder: true } });
    const api = fake(get);
    const below = `${api.calls.find((c) => c.op === 'read')!.repository}\nfonts`;
    button(root, /Edit properties/).click();
    await settle(fixture);
    const d = dialog();
    button(d, /Add property/).click();
    await settle(fixture);
    for (const [selector, v] of [['.props-key-input', 'release'], ['.props-value-input', '2026.12']] as const) {
      const input = d.querySelector<HTMLInputElement>(selector)!;
      input.value = v;
      input.dispatchEvent(new Event('input'));
    }
    const box = d.querySelector<HTMLInputElement>('.props-recursive input[type="checkbox"]')!;
    const toggle = async () => {
      box.click();
      await settle(fixture);
      return d.querySelector('[data-testid="props-reach"]');
    };
    expect(d.querySelector('[data-testid="props-reach"]')).toBeNull();
    expect(text((await toggle())!)).toBe('Nothing is below this folder.');
    expect(await toggle()).toBeNull();
    api.below.set(below, 1);
    expect(text((await toggle())!)).toBe('Changes this folder and 1 file or folder below it.');
    await toggle();
    api.below.set(below, 1240);
    expect(text((await toggle())!)).toBe('Changes this folder and 1,240 files and folders below it.');
    expect(button(d, 'Save properties').disabled).toBe(false);
    await toggle();
    api.below.set(below, 100_000);
    expect(text((await toggle())!)).toContain('Too many files and folders for one change: the most is 100,000.');
    expect(button(d, 'Save properties').disabled).toBe(true);
    // The folder alone can still be changed.
    await toggle();
    expect(button(d, 'Save properties').disabled).toBe(false);
  });

  it('R-STOR-020 a count that cannot be read is shown with its cause and does not hold the change back', async () => {
    const { root, fixture, get } = await render({ inputs: { path: 'fonts', folder: true } });
    button(root, /Edit properties/).click();
    await settle(fixture);
    const d = dialog();
    button(d, /Add property/).click();
    await settle(fixture);
    for (const [selector, v] of [['.props-key-input', 'release'], ['.props-value-input', '2026.12']] as const) {
      const input = d.querySelector<HTMLInputElement>(selector)!;
      input.value = v;
      input.dispatchEvent(new Event('input'));
    }
    fake(get).failure = new ApiError(503, { code: 'service_unavailable' }, 'req-1');
    d.querySelector<HTMLInputElement>('.props-recursive input[type="checkbox"]')!.click();
    await settle(fixture);
    expect(d.querySelector('[data-testid="props-reach"] quader-error-notice')).not.toBeNull();
    expect(button(d, 'Save properties').disabled).toBe(false);
  });
});
