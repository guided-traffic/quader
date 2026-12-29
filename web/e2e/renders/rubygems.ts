import { createHash } from 'node:crypto';
import { gzipSync } from 'node:zlib';
import { APIRequestContext } from '@playwright/test';
import { edge } from './paths';
import { Api, expectStatus, filledFrom, patient, tarEntry } from './seed';

/*
 * The gems of the renders (formats/rubygems.md R-GEMS-009, R-GEMS-012, R-GEMS-024, R-GEMS-025). The seed pushes each .gem with one POST of
 * `api/v1/gems`, as `gem push` sends it: the token alone, the .gem as the body. Each .gem is a plain tar of metadata.gz (the specification's
 * YAML as `gem build` writes it), data.tar.gz and checksums.yaml.gz, a few kilobytes at most, with a fixed time in every entry, so its
 * bytes and its checksum are the same on every machine. The same .gem again answers 200, which is kept.
 *
 *   nokogiri 1.18.9      three platforms: the pure gem with a native extension, mini_portile2 and racc, two native ones with racc alone, of which
 *                        arm64-darwin is yanked; the Ruby and the RubyGems it requires, five links and a description longer than its
 *                        summary
 *   nokogiri 1.18.8      the pure gem, yanked (R-GEMS-012)
 *   racc 1.8.1           the dependency nokogiri names in this repository, so its name links; every installation builds its extension
 *   rails 8.0.2          thirteen runtime dependencies, each `= 8.0.2` but bundler's
 *   acme-billing 2.4.0   the team's gem: runtime and development dependencies
 */

/**
 * The local repository the seed pushes to, read at Public, a remote of rubygems.org (R-GEMS-015, R-GEMS-018), whose tab Upstream the walk
 * of upstream.ts answers in the browser, and the virtual over both, the local one its deploy target (R-GEMS-021), read at Internal; all in
 * the other project.
 */
export const rubygemsRepos = { local: 'gems-local', remote: 'rubygems', virtual: 'gems' } as const;

/** The gems as the screens open them: a gem's key is its name as written (R-GEMS-003). */
export const rubygemsGem = { format: 'rubygems', name: 'nokogiri', repo: rubygemsRepos.local, version: '1.18.9', yanked: '1.18.8' } as const;
/** A gem with a native extension and no ready-built gem, whose version says what an installation runs (R-UI-221). */
export const rubygemsRacc = { format: 'rubygems', name: 'racc', repo: rubygemsRepos.local, version: '1.8.1' } as const;
export const rubygemsRails = { format: 'rubygems', name: 'rails', repo: rubygemsRepos.local, version: '8.0.2' } as const;
export const rubygemsTeamGem = { format: 'rubygems', name: 'acme-billing', repo: rubygemsRepos.local, version: '2.4.0' } as const;

interface Dep {
  readonly name: string;
  readonly req: readonly string[];
  readonly development?: boolean;
}

export interface GemSpec {
  readonly name: string;
  readonly version: string;
  readonly platform?: string;
  readonly summary: string;
  readonly description?: string;
  readonly authors: readonly string[];
  readonly email?: readonly string[];
  readonly homepage?: string;
  readonly licenses: readonly string[];
  readonly metadata?: Readonly<Record<string, string>>;
  readonly deps?: readonly Dep[];
  readonly requiredRuby?: readonly string[];
  readonly requiredRubyGems?: readonly string[];
  readonly rubygemsVersion: string;
  readonly extensions?: readonly string[];
}

const NOKOGIRI_RUBY = ['>= 3.1', '< 3.5.dev'];

const NOKOGIRI: Omit<GemSpec, 'version' | 'platform' | 'deps'> = {
  name: 'nokogiri',
  summary: 'Nokogiri (鋸) makes it easy and painless to work with XML and HTML from Ruby.',
  description:
    'Nokogiri (鋸) makes it easy and painless to work with XML and HTML from Ruby. It provides a sensible, easy-to-understand API for reading, writing, modifying, and querying documents. It is fast and standards-compliant by relying on native parsers like libxml2, libgumbo, and xerces.',
  authors: ['Mike Dalessio', 'Aaron Patterson', 'Yoko Harada', 'Akinori MUSHA', 'John Shahid', 'Karol Bucek', 'Sam Ruby', 'Craig Barnes', 'Stephen Checkoway', 'Lars Kanis', 'Sergio Arbeo', 'Timothy Elliott', 'Nobuyoshi Nakada'],
  email: ['nokogiri-talk@googlegroups.com'],
  homepage: 'https://nokogiri.org',
  licenses: ['MIT'],
  metadata: {
    bug_tracker_uri: 'https://github.com/sparklemotion/nokogiri/issues',
    changelog_uri: 'https://nokogiri.org/CHANGELOG.html',
    documentation_uri: 'https://nokogiri.org/rdoc/index.html',
    homepage_uri: 'https://nokogiri.org',
    source_code_uri: 'https://github.com/sparklemotion/nokogiri',
    rubygems_mfa_required: 'true',
  },
  requiredRuby: NOKOGIRI_RUBY,
  requiredRubyGems: ['>= 3.3.22'],
  rubygemsVersion: '3.6.9',
};

const RAILS_PARTS = [
  'activesupport',
  'actionpack',
  'actionview',
  'activemodel',
  'activerecord',
  'actionmailer',
  'activejob',
  'actioncable',
  'activestorage',
  'actionmailbox',
  'actiontext',
  'railties',
];

const GEMS: readonly GemSpec[] = [
  { name: rubygemsRacc.name, version: rubygemsRacc.version, extensions: ['ext/racc/cparse/extconf.rb'], summary: 'Racc is an LALR(1) parser generator.', authors: ['Minero Aoki', 'Aaron Patterson'], homepage: 'https://github.com/ruby/racc', licenses: ['Ruby', 'BSD-2-Clause'], requiredRuby: ['>= 2.5'], rubygemsVersion: '3.5.11' },
  { ...NOKOGIRI, version: rubygemsGem.yanked, extensions: ['ext/nokogiri/extconf.rb'], deps: [{ name: 'mini_portile2', req: ['~> 2.8.2'] }, { name: 'racc', req: ['~> 1.4'] }] },
  { ...NOKOGIRI, version: rubygemsGem.version, extensions: ['ext/nokogiri/extconf.rb'], deps: [{ name: 'mini_portile2', req: ['~> 2.8.2'] }, { name: 'racc', req: ['~> 1.4'] }] },
  { ...NOKOGIRI, version: rubygemsGem.version, platform: 'x86_64-linux-gnu', deps: [{ name: 'racc', req: ['~> 1.4'] }] },
  { ...NOKOGIRI, version: rubygemsGem.version, platform: 'arm64-darwin', deps: [{ name: 'racc', req: ['~> 1.4'] }] },
  {
    name: 'rails',
    version: rubygemsRails.version,
    summary: 'Full-stack web application framework.',
    description: 'Ruby on Rails is a full-stack web framework optimized for programmer happiness and sustainable productivity.',
    authors: ['David Heinemeier Hansson'],
    email: ['david@loudthinking.com'],
    homepage: 'https://rubyonrails.org',
    licenses: ['MIT'],
    metadata: {
      bug_tracker_uri: 'https://github.com/rails/rails/issues',
      changelog_uri: 'https://github.com/rails/rails/releases/tag/v8.0.2',
      documentation_uri: 'https://api.rubyonrails.org/v8.0.2/',
      mailing_list_uri: 'https://discuss.rubyonrails.org/c/rubyonrails-talk',
      source_code_uri: 'https://github.com/rails/rails/tree/v8.0.2',
      rubygems_mfa_required: 'true',
    },
    deps: [...RAILS_PARTS.map((name) => ({ name, req: ['= 8.0.2'] })), { name: 'bundler', req: ['>= 1.15.0'] }],
    requiredRuby: ['>= 3.2.0'],
    requiredRubyGems: ['>= 1.8.11'],
    rubygemsVersion: '3.6.2',
  },
  {
    name: rubygemsTeamGem.name,
    version: rubygemsTeamGem.version,
    summary: 'Invoices, payments and dunning of the billing service.',
    authors: ['Billing Team'],
    email: ['billing@example-company.com'],
    homepage: 'https://git.example-company.com/billing/acme-billing',
    licenses: ['Nonstandard'],
    metadata: { source_code_uri: 'https://git.example-company.com/billing/acme-billing', allowed_push_host: 'https://quader.example-company.com' },
    deps: [
      { name: 'nokogiri', req: ['~> 1.18'] },
      { name: 'rack', req: ['>= 2.2', '< 4'] },
      { name: 'money', req: ['~> 6.19'] },
      { name: 'rspec', req: ['~> 3.13'], development: true },
      { name: 'rubocop', req: ['~> 1.75'], development: true },
    ],
    requiredRuby: ['>= 3.2'],
    rubygemsVersion: '3.6.9',
  },
];

/** A YAML scalar as Psych writes a string: single-quoted, a quote doubled. */
const q = (s: string): string => `'${s.replace(/'/g, "''")}'`;

/** A Gem::Requirement's requirements at the indent, ">= 0" for none. */
function requirement(cs: readonly string[] | undefined, indent: string): string {
  const list = cs && cs.length > 0 ? cs : ['>= 0'];
  return (
    `${indent}requirements:\n` +
    list
      .map((c) => {
        const [op, v] = c.split(' ');
        return `${indent}- - "${op}"\n${indent}  - !ruby/object:Gem::Version\n${indent}    version: ${q(v!)}\n`;
      })
      .join('')
  );
}

/** The YAML of a specification as `gem build` writes metadata.gz's content. */
function specYAML(g: GemSpec): string {
  const lines: string[] = [
    '--- !ruby/object:Gem::Specification',
    `name: ${g.name}`,
    'version: !ruby/object:Gem::Version',
    `  version: ${q(g.version)}`,
    `platform: ${g.platform ?? 'ruby'}`,
    'authors:',
    ...g.authors.map((a) => `- ${q(a)}`),
    'bindir: bin',
    'cert_chain: []',
    'date: 2025-08-01 00:00:00.000000000 Z',
  ];
  let out = lines.join('\n') + '\n';
  const deps = g.deps ?? [];
  out += deps.length === 0 ? 'dependencies: []\n' : 'dependencies:\n';
  for (const d of deps) {
    const req = requirement(d.req, '    ');
    out += `- !ruby/object:Gem::Dependency\n  name: ${d.name}\n  requirement: !ruby/object:Gem::Requirement\n${req}`;
    out += `  type: :${d.development ? 'development' : 'runtime'}\n  prerelease: false\n  version_requirements: !ruby/object:Gem::Requirement\n${req}`;
  }
  if (g.description) out += `description: ${q(g.description)}\n`;
  out += 'email:\n' + (g.email ?? []).map((e) => `- ${e}\n`).join('');
  out += 'executables: []\n' + (g.extensions ? 'extensions:\n' + g.extensions.map((e) => `- ${e}\n`).join('') : 'extensions: []\n');
  out += 'extra_rdoc_files: []\nfiles:\n' + `- lib/${g.name}.rb\n`;
  if (g.homepage) out += `homepage: ${g.homepage}\n`;
  out += 'licenses:\n' + g.licenses.map((l) => `- ${l}\n`).join('');
  const meta = Object.entries(g.metadata ?? {});
  out += meta.length === 0 ? 'metadata: {}\n' : 'metadata:\n' + meta.map(([k, v]) => `  ${k}: ${q(v)}\n`).join('');
  out += 'rdoc_options: []\nrequire_paths:\n- lib\n';
  out += 'required_ruby_version: !ruby/object:Gem::Requirement\n' + requirement(g.requiredRuby, '  ');
  out += 'required_rubygems_version: !ruby/object:Gem::Requirement\n' + requirement(g.requiredRubyGems, '  ');
  out += `requirements: []\nrubygems_version: ${g.rubygemsVersion}\nspecification_version: 4\nsummary: ${q(g.summary)}\ntest_files: []\n`;
  return out;
}

const gz = (b: Buffer): Buffer => {
  const out = gzipSync(b, { level: 9 });
  // A fixed MTIME and OS in the gzip header: the same .gem on every machine.
  out.writeUInt32LE(0, 4);
  out[9] = 0xff;
  return out;
};
const hex = (alg: 'sha256' | 'sha512', b: Buffer): string => createHash(alg).update(b).digest('hex');

/** The .gem Upload gem's walk chooses (R-GEMS-011): rack, a pure gem the seed does not push, which the walk's answer stores. */
export const rubygemsUpload: GemSpec = {
  name: 'rack',
  version: '3.1.8',
  summary: 'A modular Ruby webserver interface.',
  authors: ['Leah Neukirchen'],
  homepage: 'https://github.com/rack/rack',
  licenses: ['MIT'],
  requiredRuby: ['>= 2.4.0'],
  rubygemsVersion: '3.5.22',
};

/** The .gem of a specification: metadata.gz, data.tar.gz and checksums.yaml.gz with the SHA256 and SHA512 of the two. */
export function gemFile(g: GemSpec): Buffer {
  const full = g.platform ? `${g.name}-${g.version}-${g.platform}` : `${g.name}-${g.version}`;
  const meta = gz(Buffer.from(specYAML(g)));
  const data = gz(Buffer.concat([tarEntry(`lib/${g.name}.rb`, Buffer.from(`# ${full}\n`)), Buffer.alloc(1024)]));
  const sums = gz(
    Buffer.from(
      `---\nSHA256:\n  metadata.gz: ${hex('sha256', meta)}\n  data.tar.gz: ${hex('sha256', data)}\nSHA512:\n  metadata.gz: ${hex('sha512', meta)}\n  data.tar.gz: ${hex('sha512', data)}\n`,
    ),
  );
  return Buffer.concat([tarEntry('metadata.gz', meta), tarEntry('data.tar.gz', data), tarEntry('checksums.yaml.gz', sums), Buffer.alloc(1024)]);
}

/**
 * Pushes the gems, then yanks nokogiri 1.18.8 and the platform arm64-darwin of 1.18.9; a second run's push is a repeat, and its yank of
 * what is yanked answers 200 too.
 */
export async function seedRubygems(ctx: APIRequestContext, project: string, token: string): Promise<void> {
  const base = `/api/rubygems/${project}/${rubygemsRepos.local}/api/v1/gems`;
  for (const g of GEMS) {
    const res = await patient(() => ctx.post(base, { data: gemFile(g), headers: { Authorization: token, 'Content-Type': 'application/octet-stream' } }));
    await expectStatus(res, [200], `push ${g.name} ${g.version} ${g.platform ?? 'ruby'}`);
  }
  for (const what of [`version=${rubygemsGem.yanked}`, `version=${rubygemsGem.version}&platform=arm64-darwin`]) {
    const yank = await patient(() =>
      ctx.delete(`${base}/yank`, {
        data: `gem_name=nokogiri&${what}`,
        headers: { Authorization: token, 'Content-Type': 'application/x-www-form-urlencoded' },
      }),
    );
    await expectStatus(yank, [200], `yank nokogiri ${what}`);
  }
}

/**
 * Gives the remote of rubygems.org the stored `versions` a build of the virtual's index reads. A change of a member builds that index at
 * once, and the build fetches the `versions` of a remote member that stored none (R-GEMS-020), so putting the remote online at the end of
 * the seed asked index.rubygems.org. It stores the file of the local repository, whose gems the virtual serves from the local member
 * already, so the virtual lists the same gems.
 */
export async function seedRubygemsVersions(admin: Api, ctx: APIRequestContext, project: string, token: string): Promise<void> {
  await filledFrom(admin, project, rubygemsRepos.remote, `${edge}/api/rubygems/${project}/${rubygemsRepos.local}/`, async () => {
    const res = await patient(() => ctx.get(`/api/rubygems/${project}/${rubygemsRepos.remote}/versions`, { headers: { Authorization: `Bearer ${token}` } }));
    await expectStatus(res, [200], `versions through ${rubygemsRepos.remote}`);
  });
}
