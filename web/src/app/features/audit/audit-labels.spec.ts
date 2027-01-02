import { REGISTERED_AUDIT_ACTIONS } from './audit-actions.fixture';
import { actionSuggestions, auditActionLabel } from './audit-labels';
import { groupSubject } from './audit-group';
import { AuditEvent, AuditGroup } from '../../api/audit-api';
import { auditPathHashes, eventTarget } from './audit-target';

describe('Audit action names', () => {
  // The fixture is the audit registry itself (internal/audit), written and kept current by a Go test: a new event type fails it
  // until the fixture is regenerated, and then fails here until the type has a name.
  it('R-UI-037 every event type of the audit registry has a plain name of its own', () => {
    expect(REGISTERED_AUDIT_ACTIONS.length).toBeGreaterThan(100);
    const unnamed = REGISTERED_AUDIT_ACTIONS.filter((action) => auditActionLabel(action) === action);
    expect(unnamed).toEqual([]);
    const names = REGISTERED_AUDIT_ACTIONS.map(auditActionLabel);
    const shared = names.filter((name, i) => names.indexOf(name) !== i);
    expect(shared).toEqual([]);
  });

  it('R-UI-037 the action filter suggests every prefix of the registry at every level, then every type with its name', () => {
    const suggested = actionSuggestions();
    const values = suggested.map((s) => s.value);
    const firstSegments = new Set(REGISTERED_AUDIT_ACTIONS.map((a) => `${a.split('.')[0]}.*`));
    for (const prefix of firstSegments) expect(values).toContain(prefix);
    for (const prefix of ['ci.*', 'ci.issuer.*', 'vulnerability.*', 'vulnerability.finding.*', 'system.backup.*', 'npm.*', 'token.*']) {
      expect(values).toContain(prefix);
    }
    // A prefix is a proper one: `npm.publish.*` covers npm.publish.manifest_mismatch, and no type is offered as its own prefix.
    expect(values).not.toContain('npm.publish.manifest_mismatch.*');
    for (const action of REGISTERED_AUDIT_ACTIONS) {
      expect(suggested.find((s) => s.value === action)?.label).toBe(auditActionLabel(action));
    }
    expect(suggested.filter((s) => s.value.endsWith('.*')).every((s) => s.label === null)).toBe(true);
    expect(new Set(values).size).toBe(values.length);
  });
});

describe('What a row of several events names', () => {
  const group = (over: Partial<AuditGroup>): AuditGroup => ({ package: 'library/ubuntu', unit: 'library/ubuntu', units: 1, versions: 1, first: [], ...over }) as AuditGroup;
  it('R-UI-283 an image pulled by its digest reads "by digest", never its digest, whether the events carry it as the version or name none', () => {
    const digest = `sha256:${'1a2b'.repeat(16)}`;
    expect(groupSubject(group({ version: digest }))).toEqual({ name: 'library/ubuntu', reference: 'by digest', count: true, title: 'library/ubuntu by digest' });
    expect(groupSubject(group({ version: '26.10' }))).toEqual({ name: 'library/ubuntu', reference: '26.10', count: false, title: 'library/ubuntu 26.10' });
  });

  it('R-UI-283 a model\'s commit reads "Commit", and a file of one by its name there, never by the hash', () => {
    const commit = '9a04e1'.repeat(6) + 'beef';
    const deleted = group({ package: 'acme/tiny', unit: 'acme/tiny', version: commit });
    expect(groupSubject(deleted)).toEqual({ name: 'acme/tiny', reference: 'Commit', count: true, title: 'acme/tiny Commit' });
    const e = { repository: 'ml/hub', path: `models/acme/tiny/${commit}/config.json`, resource: { type: 'artifact', id: null, name: null } } as AuditEvent;
    const [, file] = eventTarget(e, null, null).lines;
    expect(file!.map((p) => p.text)).toEqual(['config.json in acme/tiny, Commit']);
    expect(file![0]!.link).toContain(commit);
    expect(auditPathHashes(e.path!)).toEqual([expect.objectContaining({ value: commit })]);
  });

  it('R-UI-283 a file of a Conan revision or package reads by its name and the recipe, never by the hashes, which are its details', () => {
    const [rrev, pkg, prev] = ['5b'.repeat(16), '8f'.repeat(20), 'c3'.repeat(16)];
    const named = (path: string, format: string | null): string[] =>
      eventTarget({ repository: 'ml/cpp', path, resource: { type: 'artifact', id: null, name: null } } as AuditEvent, format, null).lines[1]!.map((p) => p.text);
    const revision = `acme/1.0.0/team/stable/${rrev}`;
    const archive = `${revision}/package/${pkg}/${prev}/conan_package.tgz`;
    for (const format of ['conan', null]) {
      expect(named(`${revision}/export/conanfile.py`, format)).toEqual(['export/conanfile.py in acme/1.0.0@team/stable']);
      expect(named(archive, format)).toEqual(['conan_package.tgz in Package of acme/1.0.0@team/stable']);
      expect(auditPathHashes(archive, format).map((h) => h.value)).toEqual([rrev, pkg, prev]);
    }
    expect(named(revision, 'conan')).toEqual(['acme/1.0.0@team/stable, Recipe revision']);
    // Another repository's path of a like shape, and a path whose format is not known, keep their names.
    expect(named(archive, 'generic')).toEqual([archive]);
    expect(named(`${revision}/notes.txt`, null)).toEqual([`${revision}/notes.txt`]);
  });
});
