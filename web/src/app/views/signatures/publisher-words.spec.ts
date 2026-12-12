import { sigstoreEntry } from '../../api/testing/fakes-signatures';
import { publishedFrom, publisherSentence } from './publisher-words';
import { entryKind, entrySentence, signatureReason } from './signature-words';

const held = (publisher: Record<string, unknown>) => sigstoreEntry({ scheme: 'pep740', publisher, trust: { ...sigstoreEntry().trust!, state: 'public' } });

describe('What the details say of a publisher statement (R-SIG-083)', () => {
  it('R-SIG-083 Published from names the five kinds in words and links the repository where the statement names one', () => {
    const cases: [Record<string, unknown>, string, string | null][] = [
      [{ kind: 'GitHub', repository: 'acme/tools', workflow: 'release.yml', environment: '', claims: {} }, 'GitHub · acme/tools · workflow release.yml', 'https://github.com/acme/tools'],
      [{ kind: 'GitLab', repository: 'group/tools', workflow_filepath: '.gitlab-ci.yml', environment: 'pypi' }, 'GitLab · group/tools · .gitlab-ci.yml', 'https://gitlab.com/group/tools'],
      [{ kind: 'Google', email: 'release@acme.example', sub: '1150' }, 'Google · release@acme.example', null],
      [
        { kind: 'CircleCI', project_id: 'p-1', pipeline_definition_id: 'd-2', vcs_origin: 'github.com/acme/tools', vcs_ref: 'refs/heads/main' },
        'CircleCI · acme/tools',
        'https://github.com/acme/tools',
      ],
      [{ kind: 'CircleCI', project_id: 'p-1', pipeline_definition_id: 'd-2', vcs_origin: null }, 'CircleCI', null],
      [{ kind: 'npm', repository: 'https://github.com/acme/tools' }, 'GitHub · acme/tools', 'https://github.com/acme/tools'],
      [{ kind: 'npm', repository: 'https://git.example.com/web/ui' }, 'git.example.com/web/ui', 'https://git.example.com/web/ui'],
      [{ kind: 'npm', repository: '' }, 'No repository named', null],
      [{ kind: 'ActiveState', organization: 'acme' }, 'ActiveState', null],
    ];
    for (const [statement, words, href] of cases) {
      const from = publishedFrom({ publisher: statement });
      expect(from?.words).toBe(words);
      expect(from?.href).toBe(href);
    }
    expect(publishedFrom({})).toBeNull();
  });

  it('R-SIG-083 an issuer of the statement names its forge: an Enterprise Server its own host, an Enterprise Cloud github.com', () => {
    const ghes = publishedFrom({ publisher: { kind: 'GitHub', repository: 'acme/tools', workflow: 'release.yml', claims: { issuer: 'https://token.actions.ghe.acme.example' } } });
    expect(ghes?.words).toBe('GitHub · ghe.acme.example/acme/tools · workflow release.yml');
    expect(ghes?.href).toBe('https://ghe.acme.example/acme/tools');
    const cloud = publishedFrom({ publisher: { kind: 'GitHub', repository: 'acme/tools', workflow: 'release.yml', claims: { issuer: 'https://token.actions.githubusercontent.com/acme' } } });
    expect(cloud?.href).toBe('https://github.com/acme/tools');
    const gitlab = publishedFrom({ publisher: { kind: 'GitLab', repository: 'web/tools', workflow_filepath: 'ci/release.yml', claims: { issuer: 'https://gitlab.acme.example' } } });
    expect(gitlab?.words).toBe('GitLab · gitlab.acme.example/web/tools · ci/release.yml');
  });

  it('R-SIG-083 the statement\'s members but its kind are lines for the technical details; an empty one is left out', () => {
    const from = publishedFrom({ publisher: { kind: 'GitHub', repository: 'acme/tools', workflow: 'release.yml', environment: '', claims: { issuer: 'https://x.example' } } });
    expect(from?.lines).toEqual(['repository: acme/tools', 'workflow: release.yml', 'claims: {"issuer":"https://x.example"}']);
  });

  it('R-SIG-083 the sentence of each verdict: held, held to another publisher, a kind Quader does not compare, and no statement', () => {
    const github = { kind: 'GitHub', repository: 'acme/tools', workflow: 'release.yml' };
    expect(entrySentence(held(github))).toBe('Signed by the workflow its publisher names. A trust anchor knows the signer.');
    expect(entrySentence(held({ kind: 'Google', email: 'release@acme.example' }))).toBe('Signed by the account its publisher names. A trust anchor knows the signer.');
    expect(entrySentence({ ...held({ kind: 'npm', repository: 'https://github.com/acme/tools' }), trust: null })).toBe(
      'Signed by a workflow of the repository this package names. No trust anchor knows this signer.',
    );
    const other = 'https://github.com/fork/tools/.github/workflows/nightly.yml@refs/heads/main';
    expect(entrySentence({ ...held(github), state: 'invalid', reason: 'publisher_mismatch', trust: null, identity: other })).toBe(
      `Signed by ${other}, not by the publisher this package names.`,
    );
    expect(entrySentence({ ...held(github), state: 'invalid', reason: 'publisher_mismatch', trust: null, identity: undefined })).toBe(
      'Signed with a key, not by the publisher this package names.',
    );
    expect(entrySentence({ ...held({ kind: 'ActiveState' }), state: 'unsupported', reason: 'publisher_unknown', trust: null })).toBe(
      'This package names a publisher of the kind ActiveState, which Quader does not compare, so who signed it is not checked.',
    );
    // Another failure than the publisher's keeps the sentence of R-SIG-035; no statement changes nothing.
    expect(publisherSentence({ ...held(github), state: 'invalid', reason: 'subject_mismatch', trust: null })).toBeNull();
    expect(entrySentence({ ...held(github), state: 'invalid', reason: 'subject_mismatch', trust: null })).toBe(
      'The signature does not match the content: the signature names other content.',
    );
    expect(entrySentence(sigstoreEntry())).toBe('The signature matches the content. A trust anchor knows the signer.');
    expect(signatureReason('publisher_mismatch')).toBe('not signed by the publisher the package names');
  });

  it('R-SIG-083 the kind names PyPI\'s publish attestation and an SLSA provenance', () => {
    expect(entryKind({ role: 'publisher', scheme: 'pep740' })).toBe('Publisher attestation · PEP 740');
    expect(entryKind({ role: 'provenance', scheme: 'pep740', predicateType: 'https://slsa.dev/provenance/v1' })).toBe('Provenance attestation · SLSA');
    expect(entryKind({ role: 'provenance', scheme: 'sigstore-bundle', predicateType: 'https://slsa.dev/provenance/v1' })).toBe('Provenance attestation · SLSA');
    expect(entryKind({ role: 'provenance', scheme: 'sigstore-bundle' })).toBe('Provenance attestation');
  });
});
