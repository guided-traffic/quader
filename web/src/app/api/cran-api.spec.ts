import { describe, expect, it } from 'vitest';
import { CranTarget, cranFileName, cranKind, cranPath, cranTargetProblem, descriptionFacts, macBuilds, readCranFacts } from './cran-api';
import { cranTarGz, cranZip, description } from './testing/cran-files';

const target = (t: Partial<CranTarget>): CranTarget => ({
  kind: 'source', name: 'acmehello', version: '1.0.0', minor: '', build: '', system: '', file: 'acmehello_1.0.0.tar.gz', ...t,
});

describe('What the screen reads of an R package file (R-CRAN-013)', () => {
  it('R-CRAN-013 reads Package, Version and Built of the DESCRIPTION of a .tar.gz, a .tgz and a .zip', async () => {
    expect(await readCranFacts(await cranTarGz('acmehello_1.0.0.tar.gz', description('acmehello', '1.0.0')))).toEqual({
      name: 'acmehello', version: '1.0.0', built: null,
    });
    const mac = description('acmehello', '1.0-2', 'R 4.6.2; aarch64-apple-darwin20; 2026-12-20 10:11:19 UTC; unix');
    expect(await readCranFacts(await cranTarGz('acmehello_1.0-2.tgz', mac))).toEqual({
      name: 'acmehello', version: '1.0-2', built: { minor: '4.6', platform: 'aarch64-apple-darwin20' },
    });
    const win = description('acmehello', '1.0.0', 'R 4.5.1; x86_64-w64-mingw32; 2026-12-20 10:11:19 UTC; windows');
    expect((await readCranFacts(await cranZip('acmehello_1.0.0.zip', win)))?.built).toEqual({ minor: '4.5', platform: 'x86_64-w64-mingw32' });
  });

  it('R-CRAN-013 reads nothing of an archive the browser does not decompress, a file that is no package, or a DESCRIPTION without a version', async () => {
    expect(await readCranFacts(new File([new Uint8Array(64)], 'acmehello_1.0.0_R_x86_64-pc-linux-gnu.tar.xz'))).toBeNull();
    expect(await readCranFacts(new File(['not gzip'], 'acmehello_1.0.0.tar.gz'))).toBeNull();
    expect(descriptionFacts('Package: acmehello\nTitle: x\n')).toBeNull();
    expect(descriptionFacts('Package: 1bad\nVersion: 1.0\n')).toBeNull();
  });

  it('R-CRAN-002 the kind by the name and Built, the name of an R 4.6 binary, and the macOS builds R uses', () => {
    expect(cranKind('a_1.0.tar.gz', null)).toBe('source');
    expect(cranKind('a_1.0.tar.gz', { name: 'a', version: '1.0', built: { minor: '4.6', platform: 'x86_64-pc-linux-gnu' } })).toBe('custom');
    expect([cranKind('a_1.0.zip', null), cranKind('a_1.0.tgz', null), cranKind('a_1.0_R_x.tar.zst', null), cranKind('a.rds', null)]).toEqual([
      'windows', 'macos', 'custom', null,
    ]);
    expect(cranFileName('Matrix_1.7-4_R_x86_64-pc-linux-gnu.tar.xz')).toEqual({ name: 'Matrix', version: '1.7-4' });
    expect(cranFileName('notes.txt')).toBeNull();
    expect(macBuilds('4.6', 'aarch64-apple-darwin20')).toEqual(['sonoma-arm64', 'big-sur-arm64']);
    expect(macBuilds('4.5', 'aarch64-apple-darwin20')).toEqual(['big-sur-arm64']);
    expect(macBuilds('4.6', 'x86_64-apple-darwin20')).toEqual(['big-sur-x86_64']);
  });

  it('R-CRAN-002 the path of each kind, none while a part is missing or not R\'s', () => {
    expect(cranPath(target({}))).toBe('src/contrib/acmehello_1.0.0.tar.gz');
    expect(cranPath(target({ kind: 'windows', minor: '4.6' }))).toBe('bin/windows/contrib/4.6/acmehello_1.0.0.zip');
    expect(cranPath(target({ kind: 'macos', minor: '4.6', build: 'sonoma-arm64' }))).toBe('bin/macosx/sonoma-arm64/contrib/4.6/acmehello_1.0.0.tgz');
    const file = 'acmehello_1.0.0_R_x86_64-pc-linux-gnu.tar.xz';
    expect(cranPath(target({ kind: 'custom', minor: '4.6', system: 'linux', build: 'noble-x86_64', file }))).toBe(
      `bin/linux/noble-x86_64/contrib/4.6/${file}`,
    );
    expect(cranPath(target({ kind: 'custom', minor: '4.6', system: 'linux', build: '', file }))).toBeNull();
    expect(cranTargetProblem(target({ kind: 'custom', minor: '4.6', system: 'windows', build: 'x' }))).toBe('system');
    expect(cranTargetProblem(target({ kind: 'macos', minor: '4', build: 'sonoma-arm64' }))).toBe('minor');
    expect(cranTargetProblem(target({ kind: 'macos', minor: '4.6', build: 'Sonoma' }))).toBe('build');
  });
});
