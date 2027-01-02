import { restoreResult, trashOperation } from '../../../api/testing/fakes-trash';
import { formatTime } from '../../../shared/time-format';
import { causeText, conanAlsoDeleted, daysLeft, deleteFate, deletedPart, deletionHashes, deletionName, entryName, keptText, restoreOutcome, restoreRefusalText, trashApplies } from './trash-model';

// The pure part of the trash screens (api-and-ui.md R-UI-014, Q-UI-2076): a deletion's name, the days it is kept, a restore's outcome and
// the delete dialog's sentence. Plain functions, milliseconds.

const NOW = Date.parse('2026-12-14T10:00:00Z');
const DIGEST = 'sha256:' + 'ab'.repeat(32);

describe('The trash model', () => {
  it('R-UI-014 R-UI-283 a deletion is named by its version, else its package, else its path, and never by a digest', () => {
    expect(deletionName(trashOperation({ package: 'lib', version: '4.3', path: 'lib/-/lib-4.3.tgz' }))).toBe('lib 4.3');
    // An image's manifest deleted with its tag is named by the image and the tag (Q-API-540).
    expect(deletionName(trashOperation({ package: 'portal/api', version: '1.4.0', path: `portal/api/_manifests/${DIGEST}` }))).toBe('portal/api 1.4.0');
    expect(deletionName(trashOperation({ package: 'portal/api', version: null, path: `portal/api/_manifests/${DIGEST}` }))).toBe('portal/api');
    expect(deletionName(trashOperation({ path: 'installers/1.4/QuaderSetup.msi' }))).toBe('installers/1.4/QuaderSetup.msi');
    expect(deletionName(trashOperation({ path: `portal/api/_manifests/${DIGEST}` }))).toBe('Manifest of image portal/api');
    // A file its upstream names by a content address (Q-UI-2625).
    const gem = { path: 'gems/acme-1.0-a6fa4896.gem', label: 'java' };
    expect(deletionName(trashOperation(gem))).toBe('acme-1.0.gem, java');
    expect(entryName({ format: 'rubygems', path: 'gems' }, gem.path, gem.label)).toBe('acme-1.0.gem, java');
  });

  it('R-UI-283 a deleted commit is named by its model and its time, never by its hash', () => {
    const commit = '9a04e1'.repeat(6) + 'beef';
    const path = `models/acme/tiny/${commit}`;
    const op = { format: 'huggingface', package: 'acme/tiny', version: commit, path, committedAt: '2026-12-03T10:00:00Z' };
    const shown = formatTime(op.committedAt);
    expect(deletionName(trashOperation(op))).toBe(`acme/tiny, Commit from ${shown}`);
    expect(deletionName(trashOperation({ ...op, committedAt: null }))).toBe('acme/tiny, Commit');
    expect(deletionHashes(trashOperation(op))).toEqual([expect.objectContaining({ value: commit })]);
    expect(deletionHashes(trashOperation({ package: 'lib', version: '4.3', path: 'lib/-/lib-4.3.tgz' }))).toEqual([]);
    // An image's tag that is a commit, by the words of its pages (Q-OCI-356).
    expect(deletionName(trashOperation({ format: 'oci', package: 'portal/api', version: 'sha-4f2a9c1', path: 'portal/api/_tags/sha-4f2a9c1' }))).toBe('portal/api, Commit tag');
    // A file of it by its place there; one of a model deleted whole with the commit it lay in, the hash among its checksums.
    expect(entryName({ format: op.format, path }, `${path}/onnx/model.onnx`)).toBe('onnx/model.onnx');
    const whole = { format: op.format, path: 'models/acme/tiny' };
    expect(entryName(whole, `${path}/onnx/model.onnx`)).toBe('onnx/model.onnx in acme/tiny, Commit');
    // With the time of its own commit, which tells it from the same file of another commit.
    expect(entryName(whole, `${path}/onnx/model.onnx`, undefined, op.committedAt)).toBe(`onnx/model.onnx in acme/tiny, Commit from ${shown}`);
  });

  it('R-UI-283 two commits of one minute read differently in the trash can: their time stands in full, with its seconds', () => {
    const [first, second] = ['a1'.repeat(20), 'b2'.repeat(20)];
    const times = ['2027-01-02T04:25:07Z', '2027-01-02T04:25:33Z'] as const;
    const op = { format: 'huggingface', package: 'acme/tiny', path: 'models/acme/tiny' };
    expect([first, second].map((version, i) => deletionName(trashOperation({ ...op, version, committedAt: times[i] })))).toEqual(
      times.map((at) => `acme/tiny, Commit from ${formatTime(at)}`),
    );
    const files = [first, second].map((commit, i) => entryName(op, `${op.path}/${commit}/labels.json`, undefined, times[i]));
    expect(files).toEqual(times.map((at) => `labels.json in acme/tiny, Commit from ${formatTime(at)}`));
    expect(new Set(files).size).toBe(2);
  });

  it('R-UI-283 a file of a deleted Conan version is named by its name, the recipe and its revision\'s time, and the hashes are details', () => {
    const [rrev, pkg, prev] = ['5b'.repeat(16), '8f'.repeat(20), 'c3'.repeat(16)];
    const revision = `acme/1.0.0/_/_/${rrev}`;
    const archive = `${revision}/package/${pkg}/${prev}/conan_package.tgz`;
    const at = '2026-12-30T09:00:00Z';
    const names = (path: string): string[] => [
      entryName({ format: 'conan', path }, `${revision}/export/conanfile.py`, undefined, at),
      entryName({ format: 'conan', path }, archive, undefined, at),
    ];
    const binary = `conan_package.tgz in Package of acme/1.0.0, ${formatTime(at)}`;
    expect(names('acme/1.0.0')).toEqual([`export/conanfile.py in acme/1.0.0, ${formatTime(at)}`, binary]);
    expect(names(revision)).toEqual(['export/conanfile.py', binary]);
    expect(entryName({ format: 'conan', path: `${revision}/package/${pkg}/${prev}` }, archive, undefined, at)).toBe('conan_package.tgz');
    const op = { format: 'conan', package: 'acme', version: '1.0.0' };
    expect(deletionHashes(trashOperation({ ...op, path: revision })).map((h) => h.value)).toEqual([rrev]);
    expect(deletionHashes(trashOperation({ ...op, path: `${revision}/package/${pkg}/${prev}` })).map((h) => h.value)).toEqual([rrev, pkg, prev]);
    expect(deletionHashes(trashOperation({ ...op, path: 'acme/1.0.0' }))).toEqual([]);
  });

  it('R-CONAN-015 R-UI-283 a deletion of a part of a Conan version says which part in words, and its refused restore what to do first', () => {
    const [recipe, binary] = ['ab'.repeat(16), 'cd'.repeat(20)];
    const part = (path: string) => deletedPart(trashOperation({ package: 'hello', version: '1.0.0', path }));
    expect(part('hello/1.0.0')).toBeNull();
    expect(part(`hello/1.0.0/_/_/${recipe}`)).toBe('Recipe revision');
    expect(part(`hello/1.0.0/_/_/${recipe}/export`)).toBe('Recipe revision');
    expect(part(`hello/1.0.0/acme/stable/${recipe}/package`)).toBe('Every binary of a recipe revision');
    expect(part(`hello/1.0.0/_/_/${recipe}/package/${binary}/${recipe}`)).toBe('Binary');
    // One file takes its whole revision with it; a file that went alone (of an unfinished upload, below `metadata/`) is named by itself.
    const file = (path: string, items: number) => deletedPart(trashOperation({ package: 'hello', version: '1.0.0', path, items }));
    expect(file(`hello/1.0.0/_/_/${recipe}/export/conanfile.py`, 6)).toBe('Recipe revision');
    expect(file(`hello/1.0.0/_/_/${recipe}/export/conanfile.py`, 1)).toBeNull();
    expect(file(`hello/1.0.0/_/_/${recipe}/export/metadata/sign`, 2)).toBeNull();
    expect(deletedPart(trashOperation({ path: `a/b/c/d/${recipe}` }))).toBeNull();
    // With the revision's time the server sends, the part is named by it, never by its hash (Q-UI-2432).
    const at = '2026-12-19T11:37:00Z';
    const timed = (path: string) => deletedPart(trashOperation({ package: 'hello', version: '1.0.0', path, revisedAt: at }));
    const shown = formatTime(at);
    expect(timed(`hello/1.0.0/_/_/${recipe}`)).toBe(`Recipe revision of ${shown}`);
    expect(timed(`hello/1.0.0/_/_/${recipe}/package`)).toBe(`Every binary of the recipe revision of ${shown}`);
    expect(timed(`hello/1.0.0/_/_/${recipe}/package/${binary}/${recipe}`)).toBe(`Binary of ${shown}`);
    expect(timed(`hello/1.0.0/_/_/${recipe}`)).not.toContain(recipe);
    expect(restoreRefusalText('conan_recipe_missing')).toBe('The recipe revision of this binary is not in the repository: restore that first.');
    expect(restoreRefusalText('nuget_package_missing')).toBe('The package of these symbols is not in the repository: restore that first.');
  });

  it('R-AUTHZ-018 a restore of a package with other owners says who restores it', () => {
    expect(restoreRefusalText('package_owned_by_other_owner')).toBe('This package has other owners: one of them, or someone who manages the repository, restores it.');
  });

  it('R-HF-036 a refused restore of a Hugging Face model says what to do first', () => {
    expect(restoreRefusalText('huggingface_too_many_refs')).toBe('The model or dataset would then have more than 10,000\u00a0branches and tags: delete some of them first.');
    expect(restoreRefusalText('package_exists')).toBe('It was created again under the same name after the deletion: delete the new one first.');
    expect(restoreRefusalText('another_formats_code')).toBe('The repository refused it.');
  });

  it('R-CONAN-015 the question before a deletion says what else of a Conan revision goes', () => {
    const recipe = `hello/1.0.0/_/_/${'ab'.repeat(16)}`;
    const binary = `${recipe}/package/${'cd'.repeat(20)}/${'ef'.repeat(16)}`;
    const whole = 'A recipe revision goes whole: its other files and its binaries go with it.';
    expect([`${recipe}/export`, `${recipe}/export/conanfile.py`].map(conanAlsoDeleted)).toEqual([whole, whole]);
    expect(conanAlsoDeleted(`${binary}/conaninfo.txt`)).toBe('A binary goes whole: its other files go with it.');
    for (const path of ['hello/1.0.0', recipe, `${recipe}/package`, binary, `${recipe}/export/metadata/log.txt`, `${binary}/metadata/log.txt`]) {
      expect(conanAlsoDeleted(path)).toBeNull();
    }
  });

  it('R-UI-014 the time until purge counts whole days, and a passed time waits for the next cleanup', () => {
    expect(daysLeft('2026-12-28T09:12:44Z', NOW)).toBe(14);
    expect(daysLeft('2026-12-14T11:00:00Z', NOW)).toBe(1);
    expect(daysLeft('2026-12-14T09:00:00Z', NOW)).toBe(0);
    expect([14, 1, 0].map(keptText)).toEqual(['14\u00a0more days', '1\u00a0more day', 'Until the next cleanup']);
  });

  it('R-UI-014 the column Deleted says who deleted, who replaced, or that a cleanup rule removed it', () => {
    const person = (ref: string | null) => ref?.split(':')[1] ?? 'someone';
    expect(causeText(trashOperation(), person)).toBe('Deleted by anna');
    expect(causeText(trashOperation({ cause: 'overwrite' }), person)).toBe('Replaced by anna');
    expect(causeText(trashOperation({ cause: 'cleanup', trashedBy: null }), person)).toBe('Removed by a cleanup rule');
    expect(causeText(trashOperation({ cause: 'unfinished', trashedBy: null }), person)).toBe('Unfinished upload, removed automatically');
  });

  it('R-UI-014 a restore that left a file behind at a taken path offers Restore and replace; another reason does not', () => {
    const taken = restoreOutcome(
      restoreResult({
        restored: 0,
        skipped: 2,
        messages: [
          { level: 'error', path: 'a.bin', code: 'exists', text: 'Another file holds the path and overwrite is false.' },
          { level: 'error', path: 'b.bin', code: 'exists', text: 'Another file holds the path and overwrite is false.' },
        ],
      }),
    );
    expect(taken.taken).toBe(true);
    expect(taken.reasons).toEqual([{ code: 'exists', text: 'Another file holds the path and overwrite is false.', paths: ['a.bin', 'b.bin'] }]);
    const quota = restoreOutcome(restoreResult({ restored: 0, skipped: 1, messages: [{ level: 'error', path: 'a.bin', code: 'quota_exceeded', text: 'Quota.' }] }));
    expect(quota.taken).toBe(false);
  });

  it('R-UI-014 the delete dialog says the trash can and its days where it applies, and "for good" where it does not', () => {
    const on = { enabled: true, retentionDays: 14 };
    expect(trashApplies(on, 'local')).toBe(true);
    expect(trashApplies(on, 'remote')).toBe(false);
    expect(trashApplies({ enabled: false, retentionDays: 14 }, 'local')).toBe(false);
    expect(deleteFate('file', on)).toBe('The file goes to the trash can and can be restored for 14\u00a0days.');
    expect(deleteFate('item', { enabled: true, retentionDays: 1 })).toBe('It goes to the trash can and can be restored for 1\u00a0day.');
    expect(deleteFate('items', { enabled: true, retentionDays: 0 })).toBe('They go to the trash can until the next cleanup.');
    expect(deleteFate('file', null)).toBe('The file is deleted for good.');
    expect(deleteFate('items', null)).toBe('They are deleted for good.');
  });
});
