import { describe, expect, it } from 'vitest';
import keyCases from '../../../../../internal/properties/key.cases.json';
import { FAKE_RESERVED, propertySet } from '../../api/testing/fakes-properties';
import { PropertyRow, keyProblem, patchOf, rowFor, rowsOf, splitProperties, suggestionsOf, valueProblem, valuesOf } from './property-rules';

let id = 1;
const next = (): number => id++;

describe("The rules of an item's properties in the editor (R-STOR-020)", () => {
  it('R-STOR-020 splits the keys a person sets from the keys below a reserved namespace, grouped by namespace', () => {
    const s = splitProperties({ 'build.number': ['17'], 'npm.deprecated': ['x'], 'quader.origin': ['ci'], 'npm.shasum': ['ab'] }, FAKE_RESERVED);
    expect(s.own).toEqual([{ key: 'build.number', values: ['17'] }]);
    expect(s.reserved.map((g) => [g.prefix, g.entries.map((e) => e.key)])).toEqual([
      ['npm.', ['npm.deprecated', 'npm.shasum']],
      ['quader.', ['quader.origin']],
    ]);
    // A stored key that only looks like one of Quader's is a person's: it never stands under Quader's name.
    expect(splitProperties({ 'Npm.deprecated': ['x'] }, FAKE_RESERVED)).toEqual({ own: [{ key: 'Npm.deprecated', values: ['x'] }], reserved: [] });
  });

  it('R-STOR-020 refuses an empty key, a key with = , ; or |, a key below a reserved namespace and a key set twice', () => {
    expect(keyProblem('', FAKE_RESERVED, [])).toBe('empty');
    expect(keyProblem('a'.repeat(256), FAKE_RESERVED, [])).toBe('long');
    for (const k of ['a=b', 'a,b', 'a;b', 'a|b', 'a\tb']) expect(keyProblem(k, FAKE_RESERVED, [])).toBe('character');
    expect(keyProblem('a\u0085b', FAKE_RESERVED, [])).toBe('character');
    expect(keyProblem('nuget.owner', FAKE_RESERVED, [])).toBe('reserved');
    for (const k of ['Quader.x', 'NPM.x', '\u212aeep.x']) expect(keyProblem(k, [...FAKE_RESERVED, 'keep.'], [])).toBe('reserved');
    for (const k of ['npmx', 'build.name', 'ü', 'Qa Status', 'my.npm.x']) expect(keyProblem(k, FAKE_RESERVED, [])).toBeNull();
    expect(keyProblem('qa.status', FAKE_RESERVED, ['qa.status'])).toBe('twice');
    expect(keyProblem('qa.status', FAKE_RESERVED, [])).toBeNull();
    expect(valueProblem('a\tb')).toBeNull();
    expect(valueProblem('a\nb')).toBe('character');
    expect(valueProblem('x'.repeat(2401))).toBe('long');
  });

  it('R-STOR-020 counts the characters of a key and of a value as the server does: an emoji is one', () => {
    for (const n of [200, 255]) expect(keyProblem('🧱'.repeat(n), FAKE_RESERVED, [])).toBeNull();
    expect(keyProblem('🧱'.repeat(256), FAKE_RESERVED, [])).toBe('long');
    expect(valueProblem('🧱'.repeat(2400))).toBeNull();
    expect(valueProblem('🧱'.repeat(2401))).toBe('long');
  });

  it('R-STOR-020 refuses a key for what a reader does not see in it, as the server does (key.cases.json)', () => {
    const problem = { not_displayed: 'character', space: 'space', '': null } as const;
    expect(keyCases.length).toBeGreaterThanOrEqual(30);
    for (const c of keyCases) expect(keyProblem(c.key, FAKE_RESERVED, []), `${JSON.stringify(c.key)}: ${c.why}`).toBe(problem[c.refusal as keyof typeof problem]);
  });

  it('R-STOR-020 takes a value with a direction mark: a date or a number of a right-to-left locale holds one', () => {
    for (const v of ['\u0663\u0661\u200f/\u0661\u0662\u200f/\u0662\u0660\u0662\u0666', '\u200e-5', 'a\u202eb']) expect(valueProblem(v)).toBeNull();
  });

  it('R-STOR-021 offers the keys of the sets that no row holds, a key once, and puts a definition’s default into its field', () => {
    const set = propertySet();
    const rows = rowsOf([{ key: 'build.number', values: ['17'] }], [set], next);
    expect(rows[0]!.definition?.valueType).toBe('any');
    expect(suggestionsOf([set, propertySet({ name: 'other' })], rows).map((s) => [s.set, s.definition.property])).toEqual([
      ['build', 'qa.status'],
      ['build', 'targets'],
    ]);
    expect(rowFor(set.properties[1]!, next()).values).toEqual(['pending']);
    expect(rowFor(set.properties[2]!, next()).values).toEqual(['']);
  });

  it('R-STOR-020 sends only what changed: new and changed keys with their values, a removed or emptied key as null', () => {
    const stored = [
      { key: 'build.number', values: ['17'] },
      { key: 'targets', values: ['linux', 'darwin'] },
      { key: 'old', values: ['x'] },
      { key: 'gone', values: ['y'] },
    ];
    const row = (key: string, values: string[]): PropertyRow => ({ id: next(), key, values, stored: true, definition: null });
    const rows = [row('build.number', ['17']), row('targets', ['darwin', 'linux']), row('old', ['']), row('qa.status', ['passed', 'passed', ''])];
    expect(patchOf(stored, rows)).toEqual({ old: null, gone: null, 'qa.status': ['passed'] });
    expect(valuesOf(row('a', ['', 'b', 'b', 'c']))).toEqual(['b', 'c']);
  });
});
