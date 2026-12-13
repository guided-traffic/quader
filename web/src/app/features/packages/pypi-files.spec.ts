import { PackageFile } from '../../api/packages-api';
import { platformWords, pypiFile, pythonWords } from './pypi-files';

const file = (name: string): PackageFile => ({
  path: `packages/six/${name}`,
  sizeBytes: 11_053,
  storedAt: '2026-10-20T09:12:44.512Z',
  sha256: '0'.repeat(64),
  sha1: '0'.repeat(40),
  downloadUrl: `https://quader.example.net/api/pypi/web/pypi-local/packages/six/${name}`,
  contentUrl: `/api/v1/projects/web/repositories/pypi-local/content/packages/six/${name}`,
});

describe('The files of a PyPI version in words (formats/pypi.md R-PYPI-021)', () => {
  it('R-PYPI-021 the Python tags of PEP 425 are said in words', () => {
    expect(pythonWords('py3')).toBe('Python 3');
    expect(pythonWords('py2.py3')).toBe('Python 2, Python 3');
    expect(pythonWords('cp312', 'cp312')).toBe('CPython 3.12');
    expect(pythonWords('pp310', 'pypy310_pp73')).toBe('PyPy 3.10');
    expect(pythonWords('cp39', 'abi3')).toBe('CPython 3.9 or later');
    expect(pythonWords('cp313', 'cp313t')).toBe('CPython 3.13, free-threaded');
  });

  it('R-PYPI-021 the common platform tags are said in words', () => {
    expect(platformWords('any')).toBe('Any platform');
    expect(platformWords('manylinux_2_17_x86_64')).toBe('Linux (glibc 2.17 or later) x86-64');
    expect(platformWords('manylinux_2_17_x86_64.manylinux2014_x86_64')).toBe('Linux (glibc 2.17 or later) x86-64');
    expect(platformWords('manylinux1_i686')).toBe('Linux (glibc 2.5 or later) x86');
    expect(platformWords('musllinux_1_2_aarch64')).toBe('Linux (musl 1.2 or later) arm64');
    expect(platformWords('macosx_11_0_arm64')).toBe('macOS 11 arm64');
    expect(platformWords('macosx_10_9_x86_64')).toBe('macOS 10.9 x86-64');
    expect(platformWords('win_amd64')).toBe('Windows x64');
    expect(platformWords('win32')).toBe('Windows x86');
    expect(platformWords('linux_x86_64')).toBe('Linux x86-64');
  });

  it('R-PYPI-021 a tag the table does not know is shown as written', () => {
    expect(platformWords('emscripten_3_1_58_wasm32')).toBe('emscripten_3_1_58_wasm32');
    expect(pythonWords('xx9')).toBe('xx9');
  });

  it('R-PYPI-021 a wheel is read from its name, an sdist is Source, any other name is shown as it is', () => {
    const wheel = pypiFile(file('numpy-2.1.0-cp312-cp312-manylinux_2_17_x86_64.whl'));
    expect(wheel).toEqual(
      expect.objectContaining({
        name: 'numpy-2.1.0-cp312-cp312-manylinux_2_17_x86_64.whl',
        kind: 'wheel',
        python: 'CPython 3.12',
        platform: 'Linux (glibc 2.17 or later) x86-64',
        tags: 'cp312-cp312-manylinux_2_17_x86_64',
      }),
    );
    // A build tag stands between the version and the tags (PEP 427).
    expect(pypiFile(file('six-1.17.0-1-py2.py3-none-any.whl')).tags).toBe('py2.py3-none-any');
    expect(pypiFile(file('six-1.17.0.tar.gz'))).toEqual(expect.objectContaining({ kind: 'source', python: null, platform: null, tags: null }));
    expect(pypiFile(file('six-1.17.0.zip')).kind).toBe('source');
    expect(pypiFile(file('six.whl')).kind).toBe('other');
  });
});
