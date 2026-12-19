import { PackageVersion } from '../../api/packages-api';
import { FakePackagesApi } from '../../api/testing/fakes-packages';
import { VersionCommand, clientRepositories, versionCommand, versionCommandFacts, withoutBlocked } from './version-command';
import { ValueText, plainText } from '../../shared/value-list';

const at = '2026-11-21T06:30:12.000Z';

/** A command with its note as plain text, for the comparisons. */
function said(c: VersionCommand): unknown {
  return c.kind === 'note' ? { ...c, note: plainText(c.note) } : c;
}

async function version(repositories?: PackageVersion['repositories']): Promise<PackageVersion> {
  const v = await new FakePackagesApi().version('pkg_01JBQ6V7S3K9', '1.4.0');
  return repositories ? { ...v, repositories } : v;
}

describe('What the head of a version page offers a client', () => {
  it('R-UI-009 the repositories a client can use start at a virtual one that holds the version, else the first local one', async () => {
    expect(clientRepositories(await version(), false)).toEqual(['web/npm-all', 'web/npm-local']);
    const noVirtual = await version([
      { key: 'web/npm-remote', class: 'remote', publishedAt: at, arrivedBy: 'fetch', available: true, badge: false },
      { key: 'web/npm-local', class: 'local', publishedAt: at, arrivedBy: 'upload', available: true, badge: false },
    ]);
    expect(clientRepositories(noVirtual, false)).toEqual(['web/npm-local', 'web/npm-remote']);
    expect(versionCommand('npm', noVirtual, false)).toEqual({ kind: 'menu', repository: 'web/npm-local', repositories: ['web/npm-local', 'web/npm-remote'] });
  });

  it('R-UI-009 a version held only by disabled repositories names them in one sentence and has no button', async () => {
    const one = await version([
      { key: 'web/npm-local', class: 'local', publishedAt: at, arrivedBy: 'upload', available: false, badge: false },
      { key: 'web/npm-all', class: 'virtual', publishedAt: at, arrivedBy: 'upload', available: false, badge: false },
    ]);
    expect(said(versionCommand('npm', one, false))).toEqual({
      kind: 'note',
      cause: 'disabled',
      note: 'The repository web/npm-local is disabled: nobody can install this version until it is enabled again.',
    });
    // The repository is a marked value of the sentence (Q-UI-1213).
    expect((versionCommand('npm', one, false) as { note: ValueText }).note.parts).toContainEqual({ value: 'web/npm-local', stop: '' });
    const many = await version([
      { key: 'web/npm-local', class: 'local', publishedAt: at, arrivedBy: 'upload', available: false, badge: false },
      { key: 'web/npm-remote', class: 'remote', publishedAt: at, arrivedBy: 'fetch', available: false, badge: false },
    ]);
    expect(said(versionCommand('npm', many, false))).toMatchObject({
      kind: 'note',
      note: 'The repositories web/npm-local, web/npm-remote are disabled: nobody can install this version until one of them is enabled again.',
    });
    // A disabled repository beside one that serves the version is left out.
    const beside = await version([
      { key: 'web/npm-local', class: 'local', publishedAt: at, arrivedBy: 'upload', available: false, badge: false },
      { key: 'web/npm-remote', class: 'remote', publishedAt: at, arrivedBy: 'fetch', available: true, badge: false },
    ]);
    expect(versionCommand('npm', beside, false)).toEqual({ kind: 'menu', repository: 'web/npm-remote', repositories: ['web/npm-remote'] });
  });

  it('R-UI-193 a system repository is never offered: a version only it holds has the sentence why, one beside it is left out', async () => {
    const only = await version([{ key: 'upstream/scanner-trivy', class: 'remote', publishedAt: at, arrivedBy: 'fetch', available: true, badge: false }]);
    expect(said(versionCommand('oci', only, false))).toEqual({
      kind: 'note',
      cause: 'system',
      note: "Only Quader's image scanning reads this version; clients cannot install it.",
    });
    const beside = await version([
      { key: 'upstream/scanner-trivy', class: 'remote', publishedAt: at, arrivedBy: 'fetch', available: true, badge: false },
      { key: 'web/npm-local', class: 'local', publishedAt: at, arrivedBy: 'upload', available: true, badge: false },
    ]);
    expect(clientRepositories(beside, false)).toEqual(['web/npm-local']);
  });

  it('R-UI-009 a repository whose gate refuses the version offers no command: none left, the sentence why; one beside it serves', async () => {
    const v = await version();
    const file = v.files[0]!;
    const malware = { refused: true } as PackageVersion['files'][number]['malware'];
    const signatures = { refused: true } as PackageVersion['files'][number]['signatures'];
    // Refused in the only repository that holds it: neither it nor the virtual one over it is offered.
    const infected = { ...v, files: [{ ...file, malware }] };
    expect(clientRepositories(infected, false)).toEqual([]);
    expect(said(versionCommand('npm', infected, false))).toEqual({
      kind: 'note',
      cause: 'refused',
      note: 'Every repository that holds this version refuses its download: the notes below say why.',
    });
    // The signature gate decides the same way.
    expect(versionCommand('npm', { ...v, files: [{ ...file, signatures }] }, false)).toMatchObject({ kind: 'note', cause: 'refused' });
    // Refused in one of two repositories that hold it: the other and the virtual one serve it.
    const remoteUrl = '/api/v1/projects/web/repositories/npm-remote/content/' + file.path;
    const one = {
      ...v,
      repositories: [...v.repositories, { key: 'web/npm-remote', class: 'remote' as const, publishedAt: at, arrivedBy: 'fetch' as const, available: true, badge: false }],
      files: [{ ...file, signatures }, { ...file, contentUrl: remoteUrl }],
    };
    expect(clientRepositories(one, false)).toEqual(['web/npm-all', 'web/npm-remote']);
    // A file that waits for its scan keeps the command: only a refusal decides.
    const waiting = { ...v, files: [{ ...file, malware: { refused: false } as PackageVersion['files'][number]['malware'] }] };
    expect(clientRepositories(waiting, false)).toEqual(['web/npm-all', 'web/npm-local']);
  });

  it('R-UI-194 a version of the ClamAV definitions while the switch is on leads to the setup with freshclam; off, it says why', async () => {
    const held = await version([{ key: 'upstream/clamav', class: 'remote', publishedAt: at, arrivedBy: 'fetch', available: true, badge: false }]);
    expect(versionCommand('clamav', held, false)).toEqual({ kind: 'clamav', setup: ['/projects', 'upstream', 'repositories', 'clamav', 'setup'] });
    expect(versionCommand('clamav', held, true)).toMatchObject({ kind: 'note', cause: 'system' });
  });

  it('R-VULN-015 a repository the vulnerability gate blocks the version in is not offered; blocked everywhere, one sentence says why', async () => {
    const held = await version([
      { key: 'web/npm-all', class: 'virtual', publishedAt: at, arrivedBy: 'upload', available: true, badge: false },
      { key: 'web/npm-local', class: 'local', publishedAt: at, arrivedBy: 'upload', available: true, badge: false },
      { key: 'web/npm-remote', class: 'remote', publishedAt: at, arrivedBy: 'fetch', available: true, badge: false },
    ]);
    const menu = versionCommand('npm', held, false);
    // Nothing blocked: the command is the head's as before.
    expect(withoutBlocked(menu, held, [])).toBe(menu);
    // Blocked in the local one: the virtual one still reaches the remote's copy, so it stays first.
    expect(withoutBlocked(menu, held, ['web/npm-local'])).toEqual({ kind: 'menu', repository: 'web/npm-all', repositories: ['web/npm-all', 'web/npm-remote'] });
    // Blocked in every repository that holds it: the virtual one resolves to those, so no client can install it.
    expect(said(withoutBlocked(menu, held, ['web/npm-local', 'web/npm-remote']))).toEqual({
      kind: 'note',
      cause: 'blocked',
      note: 'Every repository that holds this version blocks its download for a vulnerability: the banner below names them.',
    });
    // Another note is not the gate's to change.
    const disabled = await version([{ key: 'web/npm-local', class: 'local', publishedAt: at, arrivedBy: 'upload', available: false, badge: false }]);
    expect(withoutBlocked(versionCommand('npm', disabled, false), disabled, ['web/npm-local'])).toMatchObject({ kind: 'note', cause: 'disabled' });
  });

  it("R-OCI-050 a model's packaging travels with its kind, so that the panel offers its packaging's clients; nothing else has one", async () => {
    const v = await version();
    const model = { ...v, format: 'oci', metadata: { kind: 'model', modelPackaging: 'modelpack' } };
    expect(versionCommandFacts(model, false)).toMatchObject({ kind: 'model', packaging: 'modelpack', digest: null });
    const image = { ...v, format: 'oci', metadata: { kind: 'image', modelPackaging: 'docker', digest: 'sha256:' + 'a'.repeat(64) } };
    expect(versionCommandFacts(image, false)).toMatchObject({ kind: 'image', packaging: null });
  });

  it("R-OCI-053 R-OCI-054 a build cache's and a WebAssembly component's kind travels to the panel, which offers their clients, and neither is pulled by digest", async () => {
    const v = await version();
    const digest = 'sha256:' + 'b'.repeat(64);
    expect(versionCommandFacts({ ...v, format: 'oci', metadata: { kind: 'build-cache', digest } }, false)).toMatchObject({ kind: 'build-cache', digest: null });
    expect(versionCommandFacts({ ...v, format: 'oci', metadata: { kind: 'wasm', digest } }, false)).toMatchObject({ kind: 'wasm', digest: null });
  });

  it("R-HF-050 a Hugging Face dataset's commands name it by its Hub ID with the kind dataset; a model's by its name and no kind", async () => {
    const v = await version();
    const dataset = { ...v, format: 'huggingface', name: 'datasets/acme/tickets', metadata: {} };
    expect(versionCommandFacts(dataset, false)).toMatchObject({ name: 'acme/tickets', kind: 'dataset', packaging: null, digest: null });
    expect(versionCommandFacts({ ...dataset, name: 'acme/tiny-llm' }, false)).toMatchObject({ name: 'acme/tiny-llm', kind: null });
  });

  it('a format without clients offers nothing', async () => {
    expect(versionCommand('cocoapods', await version(), false)).toEqual({ kind: 'none' });
  });
});
