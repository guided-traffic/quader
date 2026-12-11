import { PackageFile } from '../../api/packages-api';
import { heldText, refBadge, shortCommit } from './model-commit';
import { modelFiles } from './model-files';

const stored = (path: string): PackageFile => ({
  path,
  sizeBytes: 1,
  sha256: '0'.repeat(64),
  downloadUrl: `https://quader.example.net/${path}`,
  contentUrl: `/api/v1/projects/web/repositories/hf-remote/content/${path}`,
});

describe('The files and the commit of a Hugging Face model (formats/huggingface.md R-HF-014)', () => {
  it('R-HF-014 the listing names every file; a file is matched with the stored one below the commit, a file not stored has none', () => {
    const files = modelFiles(
      {
        filePrefix: 'models/acme/x/c1/',
        files: [
          { path: 'config.json', sizeBytes: 10, digest: 'abc', digestKind: 'git-sha1' },
          { path: 'model.gguf', sizeBytes: 20, digest: 'def', digestKind: 'sha256' },
          { path: 'broken' },
        ],
        fileCount: 3,
      },
      [stored('models/acme/x/c1/config.json'), stored('models/acme/x/c0/model.gguf')],
    );
    expect(files!.rows.map((f) => [f.path, f.digestKind, f.stored?.path ?? null])).toEqual([
      ['config.json', 'git-sha1', 'models/acme/x/c1/config.json'],
      ['model.gguf', 'sha256', null],
    ]);
    expect(files!.count).toBe(3);
  });

  it('R-HF-014 a version without a listing in its metadata has none: the page shows its stored files as every format does', () => {
    expect(modelFiles({}, [stored('a')])).toBeNull();
    expect(modelFiles(undefined, [])).toBeNull();
    expect(modelFiles({ filePrefix: 'p/', files: 'no list' }, [])).toBeNull();
  });

  it('R-HF-014 a commit stands by twelve hex digits; a ref is a branch, a tag or a revision; the size held is said only while some is not', () => {
    expect(shortCommit('0123456789abcdef0123456789abcdef01234567')).toBe('0123456789ab');
    expect(shortCommit('main')).toBe('main');
    expect(refBadge({ name: 'main', kind: 'branch' }).cls).toBe('badge info');
    expect(refBadge({ name: 'v1', kind: 'tag' }).title).toBe('Tag “v1” resolves to this commit now.');
    expect(refBadge({ name: 'refs/pr/1', kind: 'revision' }).cls).toBe('badge muted');
    expect(heldText(1024, 4096)).toBe('1.0\u00a0KiB of 4.0\u00a0KiB');
    expect(heldText(4096, 4096)).toBeNull();
    expect(heldText(4096, null)).toBeNull();
  });
});
