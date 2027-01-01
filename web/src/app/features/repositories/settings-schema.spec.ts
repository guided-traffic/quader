import { clearTranslations, loadTranslations } from '@angular/localize';
import { DEB_SETTINGS_SCHEMA, NPM_SETTINGS_SCHEMA, RICH_SETTINGS_SCHEMA, RPM_FORMAT } from '../../api/testing/fakes-catalog';
import { germanTranslations } from '../../testing/german';
import {
  SettingSchema,
  errorTarget,
  settingLabel,
  numberOrText,
  pruneDefaults,
  settingEntries,
  settingNodes,
  targetOf,
  valueAt,
  widthOf,
  withHostDefaults,
  withValue,
} from './settings-schema';

const SCHEMA = RICH_SETTINGS_SCHEMA as SettingSchema;

describe('Settings schema model', () => {
  it('R-UI-085 a member takes the field width of its kind: a period a duration, a size bytes, a count a number, a URL or a long string the column, any other string a name', () => {
    expect(widthOf('metadataTtlSeconds', { type: 'integer' }, 'number')).toBe('duration');
    expect(widthOf('timeout', { type: 'string' }, 'text')).toBe('duration');
    expect(widthOf('maxBodySize', { type: 'string' }, 'text')).toBe('bytes');
    expect(widthOf('maxBytes', { type: 'integer' }, 'number')).toBe('bytes');
    expect(widthOf('concurrency', { type: 'integer' }, 'number')).toBe('number');
    expect(widthOf('providerURL', { type: 'string', format: 'uri' }, 'text')).toBe('full');
    expect(widthOf('authUrl', { type: 'string', maxLength: 2048 }, 'text')).toBe('full');
    expect(widthOf('authUrl', { type: 'string', pattern: '^https?://' }, 'text')).toBe('full');
    const [url] = settingNodes({ type: 'object', properties: { providerURL: { type: ['string', 'null'], format: 'uri', maxLength: 2048 } } }, 'remote', 'npm');
    expect(url).toMatchObject({ kind: 'text', url: true, multiline: false, width: 'full' });
    expect(widthOf('origin', { type: 'string', maxLength: 64 }, 'text')).toBe('name');
    const nodes = settingNodes(RICH_SETTINGS_SCHEMA, 'remote', 'npm');
    const lines = nodes.flatMap(function flat(n): { kind: string; width?: string }[] {
      return n.kind === 'group' ? n.children.flatMap(flat) : [n];
    });
    expect(lines.filter((n) => n.kind === 'text' || n.kind === 'number').every((n) => typeof n.width === 'string')).toBe(true);
  });

  it('R-UI-021 R-ARCH-004 only the members whose x-quader-classes contain the class are rendered, each by its type, in schema order', () => {
    expect(settingNodes(SCHEMA, 'local', 'npm').map((n) => [n.kind, n.pointer])).toEqual([
      ['boolean', '/npm/latestGuard'],
    ]);
    expect(settingNodes(SCHEMA, 'virtual', 'npm').map((n) => [n.kind, n.name])).toEqual([
      ['choice', 'latestStrategy'],
    ]);

    const remote = settingNodes(SCHEMA, 'remote', 'npm');
    expect(remote.map((n) => n.name)).toEqual(['serveRemovedVersions', 'audit']);
    const audit = remote[1];
    if (audit?.kind !== 'group') throw new Error('audit is no group');
    expect(audit.id).toBe('f-npm-audit');
    // npm's units of the members (setting-texts.generated.ts) name them; a member npm's schema does not have keeps the schema's
    // title, else its name.
    expect(audit.description).toBe('How npm audit, pnpm audit and yarn npm audit are answered for this repository.');
    expect(audit.children.map((n) => [n.name, n.kind, n.id, n.label])).toEqual([
      ['mode', 'choice', 'f-npm-audit-mode', 'Mode'],
      ['providerURL', 'text', 'f-npm-audit-providerURL', 'Provider URL'],
      ['timeout', 'text', 'f-npm-audit-timeout', 'Timeout'],
      ['maxBodySize', 'text', 'f-npm-audit-maxBodySize', 'Largest audit request'],
      ['retries', 'number', 'f-npm-audit-retries', 'Retries'],
      ['hosts', 'other', 'f-npm-audit-hosts', 'hosts'],
    ]);
    expect(audit.children[0]).toMatchObject({ options: ['forward', 'disabled'], labels: ['Forward to an advisory service', 'Off'] });
    expect(audit.children[1]).toMatchObject({
      url: true,
      fallback: null,
      path: ['audit', 'providerURL'],
    });
    expect(audit.children[4]).toMatchObject({ integer: true, fallback: 2 });
  });

  it("R-UI-088 a member's title, description and value labels are its units in the reader's language; a member no format's schema has shows the schema's texts, else its name and its values as written", () => {
    loadTranslations(germanTranslations());
    try {
      const [strategy] = settingNodes(NPM_SETTINGS_SCHEMA as SettingSchema, 'virtual', 'npm');
      expect(strategy).toMatchObject({
        name: 'latestStrategy',
        label: 'Strategie für das Tag latest',
        description: 'Welches Tag latest dieses virtuelle Repository anbietet, wenn die Tags latest seiner Mitglieder voneinander abweichen.',
        labels: ['Höchste Version', 'Zuletzt veröffentlicht'],
      });
    } finally {
      clearTranslations();
    }

    const other = settingNodes(
      {
        type: 'object',
        properties: {
          named: { title: 'Named', description: 'Its own words.', type: 'boolean' },
          bare: { type: 'string', enum: ['one', 'two'], 'x-quader-enum-titles': { one: 'One' } },
        },
      },
      'remote',
      'example',
    );
    expect(other.map((n) => [n.label, n.description])).toEqual([
      ['Named', 'Its own words.'],
      ['bare', null],
    ]);
    expect(other[1]).toMatchObject({ labels: ['One', 'two'] });
  });

  it('R-NPM-038 a local npm repository is not offered forwarding: no mode Forward, no Provider URL, no Timeout; remote and virtual are', () => {
    // npm's audit member as internal/formats/npm/settings.schema.json declares it.
    const npm = {
      type: 'object',
      properties: {
        audit: {
          title: 'Security audit',
          type: 'object',
          properties: {
            mode: {
              title: 'Mode',
              type: 'string',
              enum: ['local', 'forward', 'disabled'],
              'x-quader-enum-titles': { local: "From Quader's advisory data", forward: 'Forward to an advisory service', disabled: 'Off' },
              'x-quader-enum-classes': { forward: ['remote', 'virtual'] },
            },
            providerURL: { title: 'Provider URL', type: ['string', 'null'], format: 'uri', default: null, 'x-quader-classes': ['remote', 'virtual'] },
            timeout: { title: 'Timeout', type: 'string', default: '30s', 'x-quader-classes': ['remote', 'virtual'] },
            maxBodySize: { title: 'Largest audit request', type: 'string', default: '1MiB' },
          },
        },
      },
    } as SettingSchema;
    const audit = (cls: string) => {
      const group = settingNodes(npm, cls, 'npm')[0];
      if (group?.kind !== 'group') throw new Error('audit is no group');
      return group.children;
    };
    const local = audit('local');
    expect(local.map((n) => n.label)).toEqual(['Mode', 'Largest audit request']);
    expect(local[0]).toMatchObject({ options: ['local', 'disabled'], labels: ["From Quader's advisory data", 'Off'] });
    for (const cls of ['remote', 'virtual']) {
      const children = audit(cls);
      expect(children.map((n) => n.label)).toEqual(['Mode', 'Provider URL', 'Timeout', 'Largest audit request']);
      expect(children[0]).toMatchObject({ options: ['local', 'forward', 'disabled'] });
    }
  });

  it('R-UI-021 a format without a schema, and an object whose members all belong to other classes, render nothing', () => {
    expect(settingNodes(null, 'local', 'generic')).toEqual([]);
    const onlyRemote = {
      type: 'object',
      properties: {
        audit: {
          type: 'object',
          properties: { mode: { type: 'string', 'x-quader-classes': ['remote'] } },
        },
      },
    } as SettingSchema;
    expect(settingNodes(onlyRemote, 'local', 'npm')).toEqual([]);
  });

  it('R-UI-021 the written member leaves out what equals the default and the objects that empties; required and unknown members stay', () => {
    expect(
      pruneDefaults(SCHEMA, {
        latestGuard: true,
        audit: { mode: 'forward', timeout: '45s', providerURL: null },
        future: 1,
      }),
    ).toEqual({ audit: { timeout: '45s' }, future: 1 });
    expect(pruneDefaults(SCHEMA, { audit: { mode: 'forward' }, latestGuard: false })).toEqual({
      latestGuard: false,
    });
    const required = {
      type: 'object',
      required: ['mode'],
      properties: { mode: { type: 'string', default: 'a' } },
    } as SettingSchema;
    expect(pruneDefaults(required, { mode: 'a' })).toEqual({ mode: 'a' });
    expect(pruneDefaults(null, { anything: true })).toEqual({ anything: true });
  });

  it('R-UI-021 a value is set and removed at its path without changing the original', () => {
    const before = { latestGuard: false };
    const set = withValue(before, ['audit', 'timeout'], '45s');
    expect(set).toEqual({ latestGuard: false, audit: { timeout: '45s' } });
    expect(before).toEqual({ latestGuard: false });
    expect(valueAt(set, ['audit', 'timeout'])).toBe('45s');
    expect(valueAt(set, ['audit', 'mode'])).toBeUndefined();
    expect(withValue(set, ['latestGuard'], undefined)).toEqual({ audit: { timeout: '45s' } });
  });

  it('R-UI-021 a number field sends a number only for a number as JSON writes it, otherwise the text for the server to refuse', () => {
    expect(numberOrText('')).toBeUndefined();
    expect(numberOrText(' 30 ')).toBe(30);
    expect(numberOrText('1.5')).toBe(1.5);
    expect(numberOrText('01')).toBe('01');
    expect(numberOrText('ten')).toBe('ten');
  });

  it('R-UI-021 a server field error goes to its control, else to the nearest group, else to the section', () => {
    const nodes = settingNodes(SCHEMA, 'remote', 'npm');
    expect(targetOf(nodes, '/npm/audit/timeout', 'f-npm')).toBe('f-npm-audit-timeout');
    expect(targetOf(nodes, '/npm/audit/unknown', 'f-npm')).toBe('f-npm-audit');
    expect(targetOf(nodes, '/npm/latestGuard', 'f-npm')).toBe('f-npm');
    expect(targetOf(nodes, '/npm', 'f-npm')).toBe('f-npm');
    expect(errorTarget('/npm/audit/timeout', nodes, '/npm')).toBe('f-npm-audit-timeout');
    expect(errorTarget('/includePatterns/0', nodes, '/npm')).toBe('f-includePatterns');
  });

  it('R-UI-021 a server field error is named by the label of its setting, else of the nearest group, never by a pointer the form can name', () => {
    const nodes = settingNodes(SCHEMA, 'remote', 'npm');
    const audit = nodes.find((n) => n.pointer === '/npm/audit')!;
    const timeout = audit.kind === 'group' ? audit.children.find((n) => n.pointer === '/npm/audit/timeout')! : audit;
    expect(settingLabel(nodes, '/npm/audit/timeout')).toBe(timeout.label);
    expect(settingLabel(nodes, '/npm/audit/unknown')).toBe(audit.label);
    expect(settingLabel(nodes, '/npm/latestGuard')).toBeNull();
  });

  it('R-UI-021 the review lists the written settings flattened', () => {
    expect(settingEntries({ latestGuard: false, audit: { timeout: '45s', retries: 3 } })).toEqual([
      ['latestGuard', 'false'],
      ['audit.timeout', '45s'],
      ['audit.retries', '3'],
    ]);
  });

  it('R-DEB-008 R-DEB-024 an array of strings is a list, one with an enum of items offers its options, a long string is an area, an array of anything else stays unedited', () => {
    const local = settingNodes(DEB_SETTINGS_SCHEMA as SettingSchema, 'local', 'deb');
    expect(local.map((n) => [n.name, n.kind])).toEqual([
      ['architectures', 'list'],
      ['compression', 'list'],
      ['origin', 'text'],
      ['label', 'text'],
    ]);
    expect(local[0]).toMatchObject({ options: null, fallback: ['amd64', 'arm64'] });
    expect(local[1]).toMatchObject({ options: ['xz'], fallback: [] });

    const virtual = settingNodes(DEB_SETTINGS_SCHEMA as SettingSchema, 'virtual', 'deb');
    expect(virtual.map((n) => n.name)).toEqual(['architectures', 'compression', 'origin', 'label', 'suites', 'components']);

    const remote = settingNodes(DEB_SETTINGS_SCHEMA as SettingSchema, 'remote', 'deb');
    expect(remote.map((n) => [n.name, n.kind])).toEqual([
      ['upstreamKeys', 'text'],
      ['acceptExpiredKeys', 'boolean'],
      ['acceptExpiredReleases', 'boolean'],
      ['mirror', 'group'],
    ]);
    expect(remote[0]).toMatchObject({ multiline: true, url: false });
    const mirror = remote[3];
    if (mirror?.kind !== 'group') throw new Error('mirror is no group');
    expect(mirror.children.map((n) => [n.name, n.kind, n.pointer])).toEqual([
      ['suites', 'list', '/deb/mirror/suites'],
      ['components', 'list', '/deb/mirror/components'],
      ['architectures', 'list', '/deb/mirror/architectures'],
      ['translations', 'list', '/deb/mirror/translations'],
      ['sources', 'boolean', '/deb/mirror/sources'],
    ]);
    expect(settingNodes(SCHEMA, 'remote', 'npm')[1]).toMatchObject({ kind: 'group' });
  });

  it('R-DEB-008 the written member leaves out a list equal to its default and keeps one that differs', () => {
    expect(
      pruneDefaults(DEB_SETTINGS_SCHEMA as SettingSchema, {
        architectures: ['amd64', 'arm64'],
        compression: [],
        origin: 'acme',
      }),
    ).toEqual({ origin: 'acme' });
    expect(pruneDefaults(DEB_SETTINGS_SCHEMA as SettingSchema, { architectures: ['arm64'] })).toEqual({ architectures: ['arm64'] });
    expect(
      pruneDefaults(DEB_SETTINGS_SCHEMA as SettingSchema, { mirror: { components: ['main'], suites: ['stable'] } }),
    ).toEqual({ mirror: { suites: ['stable'] } });
  });

  it('R-RPM-027 a remote of a host that names its distribution has it as the default, without the choice of none; another address offers none', () => {
    const schema = RPM_FORMAT.settingsSchema as SettingSchema;
    const field = (url: string | null) => settingNodes(withHostDefaults(schema, url), 'remote', 'rpm').find((n) => n.name === 'distribution');
    expect(field('https://DL.rockylinux.org/vault/rocky/')).toMatchObject({ kind: 'choice', fallback: 'rocky', options: ['rocky', 'alma', 'opensuse'] });
    for (const url of ['https://mirror.example/rocky/', 'https://', '', null]) {
      expect(withHostDefaults(schema, url)).toBe(schema);
      expect(field(url)).toMatchObject({ fallback: null, options: ['rocky', 'alma', 'opensuse', null] });
    }
    const rocky = withHostDefaults(schema, 'https://dl.rockylinux.org/pub/rocky/');
    expect(pruneDefaults(rocky, { distribution: 'rocky' })).toEqual({});
    expect(pruneDefaults(rocky, { distribution: 'alma' })).toEqual({ distribution: 'alma' });
    expect(withHostDefaults(null, 'https://dl.rockylinux.org/')).toBeNull();
  });
});
