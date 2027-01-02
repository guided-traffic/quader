import { CopyCode, CopyVersionResult } from '../../../api/copy-api';
import { copyResult } from '../../../api/testing/fakes-copy';
import {
  CopyReport, CopySource, clean, copyNotes, copyRefusals, outcomeOf, outcomeText, passesInAMoment, refusalText, refusedAll, reportOf, shownResults, versionLine,
} from './copy-model';

// The copy dialog's sentences of a refused item (storage.md R-STOR-019, Q-UI-2090): the record is typed over the API's list CopyCode
// (generated from api/openapi.yaml), so a missing or an unknown code fails the build; here, that each code says something of its own.
// Pure functions, milliseconds.

describe('The copy dialog\'s refusals (R-STOR-019)', () => {
  it('R-STOR-019 every code of the API\'s list has a sentence of its own, never the general one', () => {
    const said = copyRefusals();
    const general = refusalText('a code outside the list');
    expect(general).toBe('The target refused it.');
    const sentences = Object.values(said);
    expect(Object.keys(said).length).toBeGreaterThanOrEqual(40);
    for (const [code, sentence] of Object.entries(said)) {
      expect(sentence, code).not.toBe('');
      expect(sentence, code).not.toBe(general);
      expect(refusalText(code), code).toBe(sentence);
    }
    expect(new Set(sentences).size).toBe(sentences.length);
  });

  it('R-STOR-019 a move that leaves what another tag uses in the source says why, per unit and per item', () => {
    expect(refusalText('kept_in_source')).toBe('Another version in the source still uses it, so the move copied it and left it there too.');
    expect(refusalText('oci_referenced')).toBe('Another image in the source still uses it, so the move cannot take it out of the source.');
    expect(refusalText('ollama_referenced')).toBe('Another model in the source still uses it, so the move cannot take it out of the source.');
  });

  it('R-STOR-019 Ollama\'s, Terraform\'s and Maven\'s refusals say what happened', () => {
    expect(refusalText('ollama_not_cached')).toBe("The source's cache does not hold every part of the model; pull it through the remote first.");
    expect(refusalText('ollama_manifest_invalid')).toBe('The models this list names have more files together than Quader takes in one list, so nothing was copied.');
    // Terraform refuses a copy with copy_not_supported and conflict, each with its sentence.
    expect(refusalText('copy_not_supported')).toBe('Its format does not copy it between these two repositories.');
    expect(refusalText('conflict')).toBe('It conflicts with what the source or the target holds.');
    // Maven's version policy is the target's setting, said as such (formats/maven.md R-MVN-005).
    expect(refusalText('version_policy')).toBe('The target takes only releases or only snapshots, and this version is of the other kind.');
    expect(refusalText(undefined)).toBe('The target refused it.');
    expect(refusalText('constructor')).toBe('The target refused it.');
  });
});

describe('A report that takes nothing (R-UI-013)', () => {
  const report = (over: Partial<CopyReport>): CopyReport => ({ files: 0, folders: 0, unchanged: 0, bytes: 0, versions: [], refused: [], leftOut: 0, unreadable: 0, ...over });
  const refused = { level: 'error', path: 'a.zip', code: 'exists', text: 'x' } as const;
  const item = (code: CopyCode) => ({ level: 'error', path: 'a.zip', code, text: 'x' }) as const;
  const version = (outcome: 'done' | 'unchanged' | 'refused') =>
    ({ package: 'p', version: '1', targetPackage: 'p', targetVersion: '1', outcome, files: 1 }) as CopyReport['versions'][number];

  it('R-UI-013 refused all of it: nothing taken and something refused, by file or by version', () => {
    expect(refusedAll(report({ refused: [refused] }), false)).toBe(true);
    expect(refusedAll(report({ versions: [version('refused')] }), false)).toBe(true);
    // What the target holds already is no copy, so a copy of it and a refused version takes nothing.
    expect(refusedAll(report({ unchanged: 1, versions: [version('unchanged'), version('refused')], refused: [refused] }), false)).toBe(true);
  });

  it('R-UI-013 a version a remote has not described yet passes in a moment: said plainly, and never refused all of it', () => {
    expect(refusalText('not_described_yet')).toBe('Quader is still reading this version in the source; try again in a moment.');
    const waiting = { ...version('refused'), code: 'not_described_yet' as const };
    const file = { level: 'error', path: 'lib/-/lib-1.0.0.tgz', code: 'not_described_yet', text: 'x' } as const;
    expect(passesInAMoment(report({ versions: [waiting], refused: [file] }))).toBe(true);
    expect(refusedAll(report({ versions: [waiting], refused: [file] }), false)).toBe(false);
    // Beside a refusal that repeats it still passes in a moment, by file as by version.
    expect(refusedAll(report({ refused: [refused, file] }), false)).toBe(false);
    expect(refusedAll(report({ versions: [version('refused'), waiting] }), false)).toBe(false);
    // A refusal that waits for an upstream is no such refusal: the copy would only refuse again.
    expect(passesInAMoment(report({ versions: [{ ...version('refused'), code: 'pypi_page_stale' }] }))).toBe(false);
    expect(passesInAMoment(report({ refused: [refused] }))).toBe(false);
  });

  it('R-STOR-019 a check of the source that is still running passes in a moment and says to try again; what it holds does not', () => {
    for (const code of ['malware_check_pending', 'signature_check_pending', 'unavailable'] as const) {
      expect(refusalText(code), code).toContain('try again shortly');
      expect(refusedAll(report({ refused: [item(code)] }), false), code).toBe(false);
    }
    // Nothing Quader has queued brings lost bytes back, so the copy is not offered again.
    for (const code of [
      'malware_found', 'malware_not_checked', 'vulnerability_blocked', 'signature_not_verified', 'content_unavailable', 'blob_unreadable',
    ] as const) {
      expect(refusedAll(report({ refused: [item(code)] }), false), code).toBe(true);
    }
  });

  it('R-STOR-019 what the reader may not read is counted: a copy of nothing else is refused whole, and a run that left it out is not clean', () => {
    expect(reportOf(copyResult({ unreadable: 2 })).unreadable).toBe(2);
    expect(refusedAll(report({ unreadable: 2 }), false)).toBe(true);
    expect(refusedAll(report({ files: 1, unreadable: 2 }), false)).toBe(false);
    expect(clean(copyResult({ unreadable: 1 }))).toBe(false);
    expect(clean(copyResult())).toBe(true);
  });

  it('R-UI-013 R-GO-009 a version taken with a note has its sentence, is neither refused nor left out, and the run stays open to say it', () => {
    const noted = { ...version('done'), notes: [{ code: 'go_copied_unverified' as const, text: 'x' }] };
    expect(copyNotes().go_copied_unverified).toContain('treat its module as private (GONOSUMDB). To change that, download the version');
    expect(copyNotes().go_copied_unverified_not_owner).toContain('An owner of the module in the target, or someone who manages the target, can change that by copying the version again');
    expect(copyNotes().conan_metadata_missing).toContain('The package itself is whole.');
    expect(copyNotes().helm_provenance_unknown).toContain('Whether the chart was signed is not known; the copy has none from the source.');
    const r = reportOf(copyResult({ versions: [noted] }));
    expect([r.leftOut, r.refused.length, refusedAll(r, false)]).toEqual([0, 0, false]);
    expect(outcomeOf(noted)).toBe('done');
    expect(clean(copyResult({ versions: [noted] }))).toBe(false);
    expect(clean(copyResult({ versions: [version('unchanged')] }))).toBe(true);
    // Of more versions than the report has lines for, a noted and a refused one are shown before those that are only done.
    const many = [...Array.from({ length: 6 }, () => version('done')), noted, version('refused')];
    expect(shownResults(many).map((v) => v.notes?.[0]?.code ?? v.outcome)).toEqual(['go_copied_unverified', 'refused', 'done', 'done', 'done']);
    expect(shownResults([version('done'), noted])).toEqual([version('done'), noted]);
  });

  it('R-UI-013 anything taken, or nothing refused, is not refused all of it', () => {
    expect(refusedAll(report({ files: 1, refused: [refused] }), false)).toBe(false);
    expect(refusedAll(report({ folders: 1, refused: [refused] }), false)).toBe(false);
    expect(refusedAll(report({ versions: [version('done'), version('refused')] }), false)).toBe(false);
    expect(refusedAll(report({}), false)).toBe(false);
    // A move takes what the target holds already: it removes the source.
    expect(refusedAll(report({ unchanged: 1, refused: [refused] }), true)).toBe(false);
  });
});

describe('The word of a version\'s line (R-UI-013)', () => {
  const version = (outcome: 'done' | 'unchanged' | 'refused', code?: CopyReport['versions'][number]['code']) =>
    ({ package: 'p', version: '1', targetPackage: 'p', targetVersion: '1', outcome, code, files: 1 }) as CopyReport['versions'][number];

  it('R-UI-013 a refusal that passes in a moment is "not yet", any other refusal "refused", in the dry run and after it, of a copy and a move', () => {
    const waiting = version('refused', 'not_described_yet');
    for (const [dry, move] of [[true, false], [false, false], [true, true], [false, true]] as const) {
      expect(outcomeText(waiting, dry, move)).toBe('not yet');
      for (const code of ['exists', 'npm_version_exists', 'pypi_page_stale', 'go_not_cached', 'conflict', undefined] as const) {
        expect(outcomeText(version('refused', code), dry, move), String(code)).toBe('refused');
      }
    }
    expect(outcomeOf(waiting)).toBe('not-yet');
    expect(outcomeOf(version('refused', 'pypi_page_stale'))).toBe('refused');
    // A code is read only on a refusal.
    expect(outcomeOf(version('done', 'not_described_yet'))).toBe('done');
  });

  it('R-UI-013 what was taken says whether the dry run would or the run did, by copy or move', () => {
    expect([true, false].map((dry) => outcomeText(version('done'), dry, false))).toEqual(['will be copied', 'copied']);
    expect([true, false].map((dry) => outcomeText(version('done'), dry, true))).toEqual(['will be moved', 'moved']);
    expect([true, false].map((dry) => outcomeText(version('unchanged'), dry, false))).toEqual(['is there already', 'was there already']);
  });
});

describe('A version of the copy dialog by its name (R-UI-283)', () => {
  const commit = '076e1794aa2de8bde4445d532c7910cebb94ab6a';
  const other = '5a337316c145c553847662d19cbb92f94d336a6b';
  const line = (v: Partial<CopyVersionResult>): CopyVersionResult => ({
    package: 'signing/cosign', version: commit, targetPackage: 'signing/cosign', targetVersion: commit, outcome: 'done', files: 3, ...v,
  });
  const image: CopySource = {
    kind: 'version', repositories: ['ops/base-images'], format: 'oci', name: 'signing/cosign', version: commit, versionName: 'Commit tag from 19.12.2026 10:00',
  };

  it('R-UI-283 the version copied is named as its page names it, another commit tag "Commit tag", every hash behind the button', () => {
    const same = versionLine(image, line({}));
    expect([same.name, same.target]).toEqual(['signing/cosign Commit tag from 19.12.2026 10:00', null]);
    expect(same.hashes).toEqual([{ label: 'Commit tag', value: commit, copyLabel: 'Copy commit tag' }]);
    // A rename to another package keeps the tag's name; a rename to another hash names that one "Commit tag", both hashes behind the button.
    expect(versionLine(image, line({ targetPackage: 'release/cosign' })).target).toBe('release/cosign Commit tag from 19.12.2026 10:00');
    const renamed = versionLine(image, line({ targetVersion: other }));
    expect(renamed.target).toBe('signing/cosign Commit tag');
    expect(renamed.hashes.map((h) => h.value)).toEqual([commit, other]);
    // A rename to a name: the name stands, the source's hash alone behind the button.
    const named = versionLine(image, line({ targetVersion: 'v3.1.8' }));
    expect([named.target, named.hashes.map((h) => h.value)]).toEqual(['signing/cosign v3.1.8', [commit]]);
    // A path's copy reports versions the dialog was not opened for: a commit tag reads "Commit tag", a name as it is written.
    const path: CopySource = { kind: 'path', repository: 'ops/base-images', format: 'oci', path: 'signing' };
    expect(versionLine(path, line({})).name).toBe('signing/cosign Commit tag');
    expect(versionLine(path, line({ version: 'v3.1.7', targetVersion: 'v3.1.7' }))).toMatchObject({ name: 'signing/cosign v3.1.7', hashes: [] });
    // Another format's version is written as it is.
    const npm: CopySource = { kind: 'path', repository: 'web/npm-local', format: 'npm', path: 'lib' };
    expect(versionLine(npm, line({ package: 'lib', version: '1.4.0', targetPackage: 'lib', targetVersion: '1.4.0' }))).toMatchObject({ name: 'lib 1.4.0', hashes: [] });
  });
});
