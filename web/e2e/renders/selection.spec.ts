import { expect, test } from './fixture-page';
import { Kind } from './seed';
import { screens } from './screens';
import { BUDGET, BUDGET_PAIRS, FORMATS, budgetProblems, formatsOf, parseSelection, rendered } from './selection';
import { shotName } from './shot-name';

/**
 * The rule of which screens a push renders (selection.ts, Q-ARCH-1096), against the screens of screens.ts: no stack, no browser
 * page, milliseconds. Run once, in Chromium: the rule is no engine's.
 */

test.beforeEach(({ browserName }) => {
  test.skip(browserName !== 'chromium', 'the selection is the same in every engine');
});

const pairs = (ids: readonly string[]): number => screens.filter((s) => ids.includes(s.id)).reduce((n, s) => n + s.kinds.length, 0);

test('every format renders at most its budget of screens on a push that does not change it', () => {
  expect(budgetProblems(screens)).toEqual([]);
  for (const format of FORMATS) {
    expect(pairs(BUDGET[format]), format).toBeLessThanOrEqual(BUDGET_PAIRS);
    const pushed = screens.filter((s) => formatsOf(s.id)[0] === format && rendered(s.id, parseSelection('none')));
    expect(pushed.map((s) => s.id).sort(), format).toEqual([...BUDGET[format]].sort());
  }
});

test('a budget over its limit, a screen a budget names that is gone and a screen of two formats are named', () => {
  const over = [...screens.filter((s) => s.id !== 'setup-npm-local'), { id: 'setup-npm-local', kinds: Array<Kind>(BUDGET_PAIRS).fill('admin') }];
  expect(budgetProblems(over).join('\n')).toContain(`at most ${BUDGET_PAIRS}`);
  expect(budgetProblems(screens.filter((s) => s.id !== 'new-deb-local')).join('\n')).toContain('names new-deb-local, which is no screen');
  expect(budgetProblems([...screens, { id: 'package-npm-oci', kinds: ['admin' as Kind] }]).join('\n')).toContain('names the formats npm and oci');
});

test('every screen of no format renders on every push, and a named format renders whole', () => {
  const none = parseSelection('none');
  const npm = parseSelection('npm');
  for (const s of screens) {
    const [format] = formatsOf(s.id);
    if (format === undefined) expect(rendered(s.id, none), s.id).toBe(true);
    if (format === 'npm') expect(rendered(s.id, npm), s.id).toBe(true);
    if (format !== undefined && format !== 'npm') expect(rendered(s.id, npm), s.id).toBe(BUDGET[format].includes(s.id));
  }
});

test('the nightly, which names no format, renders every screen', () => {
  for (const value of [undefined, '', 'all']) {
    const all = parseSelection(value);
    expect(screens.every((s) => rendered(s.id, all))).toBe(true);
  }
  expect(() => parseSelection('cocoapods')).toThrow(/cocoapods is no format of the render set/);
  expect([...(parseSelection('npm,deb') as ReadonlySet<string>)].sort()).toEqual(['deb', 'npm']);
});

test('a picture of a tab never has the name of another screen\'s picture', () => {
  const name = (screen: string, tab: string | null): string => shotName({ screen, tab, scheme: 'light', width: 1440 });
  expect(name('package-version-nuget', 'Details')).not.toBe(name('package-version-nuget-details', null));
  expect(name('package-version', 'NuGet details')).not.toBe(name('package-version-nuget', 'Details'));
  // Two hyphens stand before the tab alone: no screen's id holds them, and none begins or ends with one.
  expect(screens.map((s) => s.id).filter((id) => !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(id))).toEqual([]);
});
