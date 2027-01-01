import type { APIRequestContext } from '@playwright/test';

import { Api, cachedSources, collection, expectStatus, lit, otherProject, patient, psql, repoId, tarGz } from './seed';

/**
 * Roles an Ansible Galaxy remote read (formats/ansible.md R-ANS-056). The render profile reaches no Galaxy, so the seed writes what the
 * remote's fills would have written: the package `role/<id>` and its versions in the remote `galaxy` of the other project, and the
 * role's facts with the upstream's README in `ansible_roles`. The README is HTML as the Galaxy renders one, with headings, a table, code
 * blocks, an image and a badge; the server sanitizes it when the page asks for it (R-ANS-039).
 *
 * - geerlingguy.pip (role/16): twenty versions, many tags, the README; the archive of its newest version names a licence, a minimum
 *   Ansible version, platforms and two entry points;
 * - acme.rolex (role/17): blocked by a rule of the remote, so its page says it is not delivered;
 * - acme.motd (role/18): only what a client's lookup writes, the owner, the name and the description, without tags and without a README;
 *   the archive of its newest version names no fact.
 *
 * And a collection of the same remote, acme.edge: its documentation is the upstream's, which has the role's README, and the role's entry
 * points come from the cached archive (R-ANS-052).
 */
export const pipRole = { format: 'ansible', name: 'role/16', display: 'geerlingguy.pip', version: '3.9.0' } as const;
export const blockedRole = { format: 'ansible', name: 'role/17', display: 'acme.rolex', version: '1.0.0' } as const;
export const bareRole = { format: 'ansible', name: 'role/18', display: 'acme.motd', version: '1.2.0' } as const;
export const remoteCollection = { format: 'ansible', name: 'acme.edge', version: '2.3.0' } as const;

const pipVersions = [
  '1.0.0', '1.1.0', '1.2.0', '1.3.0', '2.0.0', '2.0.1', '2.1.0', '2.2.0', '2.3.0', '2.4.0',
  '3.0.0', '3.1.0', '3.2.0', '3.3.0', '3.4.0', '3.5.0', '3.6.0', '3.7.0', '3.8.0', '3.9.0',
];

const pipTags = [
  'python', 'pip', 'development', 'packaging', 'system', 'web', 'django', 'flask', 'virtualenv', 'tools', 'linux', 'debian',
  'ubuntu', 'rhel', 'rocky', 'alma', 'fedora', 'centos', 'server', 'automation',
];

const pipReadme = `<h1>Ansible Role: Pip (for Python)</h1>
<p><a href="https://github.com/geerlingguy/ansible-role-pip/actions/workflows/ci.yml" rel="noopener noreferrer"><img alt="CI" src="https://github.com/geerlingguy/ansible-role-pip/actions/workflows/ci.yml/badge.svg"></a></p>
<p>An Ansible Role that installs <a href="https://pip.pypa.io/en/stable/" rel="noopener noreferrer">Pip</a> on Linux, and the Python packages you list.</p>
<h2>Requirements</h2>
<p>On RedHat/CentOS, you may need to have EPEL installed before running this role. You can use the <code>geerlingguy.repo-epel</code> role if you need a simple way to ensure it's installed.</p>
<h2>Role Variables</h2>
<p>Available variables are listed below, along with default values (see <code>defaults/main.yml</code>):</p>
<table>
<thead><tr><th>Variable</th><th>Default</th><th>What it does</th></tr></thead>
<tbody>
<tr><td><code>pip_package</code></td><td><code>python3-pip</code></td><td>The name of the package to install to get <code>pip</code> on the system. For older systems that don't have Python 3 available, you can set this to <code>python-pip</code>.</td></tr>
<tr><td><code>pip_executable</code></td><td><code>pip3</code></td><td>The role will try to autodetect the pip executable based on the <code>pip_package</code> (e.g. <code>pip</code> for Python 2 and <code>pip3</code> for Python 3).</td></tr>
<tr><td><code>pip_install_packages</code></td><td><code>[]</code></td><td>A list of packages to install with pip. Examples below.</td></tr>
</tbody>
</table>
<pre><code class="language-yaml">pip_install_packages:
  # Specify a name and version.
  - name: docker
    version: "1.2.3"
  - name: awscli
    version: "1.11.91"
  # Or specify bare packages to get the latest release.
  - docker
  - awscli
  # Or uninstall a package.
  - name: docker
    state: absent
  # Or update a package to the latest version.
  - name: docker
    state: latest
</code></pre>
<h2>Dependencies</h2>
<p>None.</p>
<h2>Example Playbook</h2>
<pre><code class="language-yaml">- hosts: all

  vars:
    pip_install_packages:
      - name: docker
      - name: awscli

  roles:
    - geerlingguy.pip
</code></pre>
<p><img alt="A diagram of the role" src="https://raw.githubusercontent.com/geerlingguy/ansible-role-pip/master/docs/diagram.png"></p>
<h2>License</h2>
<p>MIT / BSD</p>
<h2>Author Information</h2>
<p>This role was created in 2017 by <a href="https://www.jeffgeerling.com/" rel="noopener noreferrer">Jeff Geerling</a>, author of <em>Ansible for DevOps</em>.</p>
<script>alert("the sanitizer removes this")</script>
`;

/**
 * The sort key of a release `<major>.<minor>.<patch>` as Ansible Galaxy's view adapter gives it (internal/formats/versionkey), in hex: the
 * class of a version, each number as its length and its digits, the rank of a release and the version as text.
 */
function releaseKey(version: string): string {
  const hex = (s: string): string => Buffer.from(s, 'utf8').toString('hex');
  const numbers = version.split('.').map((n) => n.length.toString(16).padStart(2, '0') + hex(n));
  return `01${numbers.join('')}02${hex(version)}0001`;
}

/** The roles of the remote `galaxy` and their facts; the rule that blocks acme.rolex, through the API so that every replica reads it. */
export async function seedRoles(admin: Api): Promise<void> {
  const repo = `(SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = ${lit(otherProject)} AND r.key = 'galaxy')`;
  const pkg = (name: string, display: string): string =>
    `INSERT INTO packages (repo_id, name, display_name) SELECT ${repo}, ${lit(name)}, ${lit(display)} ON CONFLICT (repo_id, name) DO NOTHING;`;
  const versions = (name: string, list: readonly string[]): string =>
    list
      .map(
        (v, i) =>
          // With the sort key the format's view adapter gives the version, as the host's package writer stores it (Q-API-430).
          `INSERT INTO package_versions (package_id, version, display_version, created_at, sort_key, prerelease)
             SELECT id, ${lit(v)}, ${lit(v)}, now() - interval '1 day' * ${list.length - i}, '\\x${releaseKey(v)}'::bytea, false
               FROM packages WHERE repo_id = ${repo} AND name = ${lit(name)}
             ON CONFLICT DO NOTHING;`,
      )
      .join('\n');
  const tags = (list: readonly string[]): string => lit(JSON.stringify(list));
  psql(`BEGIN;
${pkg(pipRole.name, pipRole.display)}
${versions(pipRole.name, pipVersions)}
${pkg(blockedRole.name, blockedRole.display)}
${versions(blockedRole.name, ['0.9.0', '1.0.0'])}
${pkg(bareRole.name, bareRole.display)}
${versions(bareRole.name, ['1.0.0', '1.1.0', '1.2.0'])}
INSERT INTO ansible_roles (repo_id, role_id, owner, name, description, github_user, github_repo, github_branch, tags, dependencies, downloads,
                           commit_sha, imported_at, readme_state, readme_file, readme_html, readme_commit)
VALUES (${repo}, 16, 'geerlingguy', 'pip', 'Pip (Python package manager) for Linux.', 'geerlingguy', 'ansible-role-pip', 'master',
        ${tags(pipTags)}::jsonb, ${tags(['geerlingguy.repo-epel'])}::jsonb, 4182733, ${lit('5daab495728fb2b6fa35613039bd26b4034cf414')},
        now() - interval '3 days', 'available', 'README.md', ${lit(pipReadme)}, ${lit('5daab495728fb2b6fa35613039bd26b4034cf414')}),
       (${repo}, 17, 'acme', 'rolex', 'Sets up the Rolex time service of the Acme data centres.', 'acme', 'ansible-role-rolex', 'main',
        ${tags(['time', 'ntp'])}::jsonb, '[]'::jsonb, 312, '', now() - interval '20 days', 'absent', '', '', ''),
       (${repo}, 18, 'acme', 'motd', 'Writes the message of the day.', 'acme', 'ansible-role-motd', 'main', '[]'::jsonb, '[]'::jsonb, 45, '',
        now() - interval '40 days', 'absent', '', '', '')
ON CONFLICT (repo_id, role_id) DO NOTHING;
COMMIT;
`);
  const rules = `/api/v1/projects/${otherProject}/repositories/galaxy/delivery-rules`;
  const res = await patient(() => admin.post(rules, { kind: 'package', name: blockedRole.name, effect: 'block' }));
  await expectStatus(res, [200, 201, 409], `block ${blockedRole.name} in ${otherProject}/galaxy`);
}

const pipMeta = `---
dependencies: []

galaxy_info:
  role_name: pip
  author: geerlingguy
  description: Pip (Python package manager) for Linux.
  issue_tracker_url: https://github.com/geerlingguy/ansible-role-pip/issues
  company: "Midwestern Mac, LLC"
  license: "license (BSD, MIT)"
  min_ansible_version: 2.10
  platforms:
    - name: Fedora
      versions:
        - all
    - name: Debian
      versions:
        - bullseye
        - bookworm
        - trixie
    - name: Ubuntu
      versions:
        - focal
        - jammy
        - noble
    - name: EL
      versions:
        - "8"
        - "9"
  galaxy_tags:
    - system
    - pip
`;

const pipSpecs = `---
argument_specs:
  main:
    short_description: Install pip and the Python packages you list
    description:
      - Installs the package that brings C(pip) and then every package of O(pip_install_packages).
      - On a distribution that manages its Python itself, list the packages with a virtual environment.
    author:
      - Jeff Geerling
    options:
      pip_package:
        type: str
        default: python3-pip
        description: The package that brings pip on the system.
      pip_executable:
        type: path
        description:
          - The pip to run.
          - Found by O(pip_package) when it is not set.
      pip_install_packages:
        type: list
        elements: dict
        default: []
        description: The packages to install with pip.
        options:
          name:
            type: str
            required: true
            description: The name of the package.
          version:
            type: str
            description: The version to install, the newest without one.
          state:
            type: str
            choices: [absent, forcereinstall, latest, present]
            default: present
            description: What to do with the package.
          virtualenv:
            type: path
            description: The virtual environment to install the package into.
  uninstall:
    short_description: Remove the packages again
    options:
      pip_uninstall_packages:
        type: list
        elements: str
        required: true
        description: The names of the packages to remove.
`;

/** The archive of a role as a source host packs one: its files below one directory. */
function roleArchive(top: string, files: Readonly<Record<string, string>>): Buffer {
  return tarGz([[`${top}/`, Buffer.alloc(0)], ...Object.entries(files).map(([path, text]) => [`${top}/${path}`, Buffer.from(text)] as const)]);
}

const roleArchives = [
  {
    role: pipRole,
    archive: roleArchive('ansible-role-pip-3.9.0', {
      'README.md': '# Ansible Role: Pip (for Python)\n',
      'defaults/main.yml': '---\npip_package: python3-pip\npip_install_packages: []\n',
      'meta/main.yml': pipMeta,
      'meta/argument_specs.yml': pipSpecs,
      'tasks/main.yml': '---\n- name: Ensure Pip is installed.\n  package:\n    name: "{{ pip_package }}"\n    state: present\n',
    }),
  },
  {
    role: bareRole,
    archive: roleArchive('ansible-role-motd-1.2.0', {
      'meta/main.yml': '---\ngalaxy_info:\n  description: A role that names nothing else.\n  platforms: []\n',
      'tasks/main.yml': '---\n- name: Say hello\n  debug:\n    msg: hello\n',
    }),
  },
];

/** The upstream's README of the role of {@link remoteCollection}, HTML as the Galaxy renders one. */
const agentReadme = `<h1>agent</h1>
<p>Installs the platform's agent and starts its service.</p>
<h2>Example Playbook</h2>
<pre><code class="language-yaml">- hosts: all
  roles:
    - role: acme.edge.agent
</code></pre>
`;

/** The upstream's README of the collection's other role, whose argument specs in the archive are no YAML (R-ANS-052). */
const brokerReadme = `<h1>broker</h1>
<p>Runs the message broker of the edge hosts and opens its port in the firewall.</p>
<h2>Example Playbook</h2>
<pre><code class="language-yaml">- hosts: brokers
  roles:
    - role: acme.edge.broker
</code></pre>
`;

/** The rows of {@link remoteCollection} beside its file: the version and the upstream's documentation, which names the roles without entry points. */
function remoteCollectionRows(remote: string, path: string): string {
  const { name, version } = remoteCollection;
  const info = { namespace: 'acme', name: 'edge', version, authors: ['Acme <ansible@acme.example>'], description: 'Roles for the edge hosts of Acme.', license: ['MIT'], tags: ['linux'] };
  const at = `${remote}, ${lit(name)}, ${lit(version)}`;
  return `
INSERT INTO ansible_collection_versions (repo_id, name, version, sort_key, item_id, sha256, size, requires_ansible, collection_info, published_by)
SELECT ${at}, '\\x${releaseKey(version)}'::bytea, i.id, i.blob_sha256, i.size, '>=2.15.0', ${lit(JSON.stringify(info))}::jsonb, 'upstream'
  FROM items i WHERE i.repo_id = ${remote} AND i.path = ${lit(path)}
ON CONFLICT DO NOTHING;
INSERT INTO ansible_version_docs (repo_id, name, version, source, generator, entry_count, total_bytes) VALUES (${at}, 'upstream', 0, 1, ${agentReadme.length})
ON CONFLICT DO NOTHING;
INSERT INTO ansible_doc_entries (repo_id, name, version, content_type, content_name, has_docs, readme_html, search_text)
VALUES (${at}, 'role', 'agent', false, ${lit(agentReadme)}, 'agent'), (${at}, 'role', 'broker', false, ${lit(brokerReadme)}, 'broker')
ON CONFLICT DO NOTHING;`;
}

/**
 * The archives of the newest version of geerlingguy.pip and of acme.motd and of the collection acme.edge as the remote caches them: each is
 * uploaded to a repository of its own, which the seed deletes again (cached.ts removeCachedSources), the remote's file row holds the same
 * bytes, and the reindex of the remote reads them, as an upgrade's does.
 */
export async function seedRoleArchives(ctx: APIRequestContext, token: string): Promise<void> {
  const remote = repoId(otherProject, 'galaxy');
  const source = repoId(otherProject, cachedSources.roles);
  const { name, version } = remoteCollection;
  psql(`
INSERT INTO packages (repo_id, name, display_name) VALUES (${remote}, ${lit(name)}, ${lit(name)}) ON CONFLICT (repo_id, name) DO NOTHING;
INSERT INTO package_versions (package_id, version, display_version, created_at, sort_key, prerelease)
SELECT id, ${lit(version)}, ${lit(version)}, now() - interval '2 days', '\\x${releaseKey(version)}'::bytea, false
  FROM packages WHERE repo_id = ${remote} AND name = ${lit(name)}
ON CONFLICT DO NOTHING;`);
  const collectionPath = `collections/acme/edge/acme-edge-${version}.tar.gz`;
  const cached = [
    ...roleArchives.map(({ role, archive }) => ({ role, archive, path: `roles/${role.name.slice('role/'.length)}/${role.version}.tar.gz` })),
    { role: remoteCollection, archive: collection('acme', 'edge', version, [['roles/broker/meta/argument_specs.yml', 'argument_specs: [\n']]), path: collectionPath },
  ];
  for (const { role, archive, path } of cached) {
    const put = await patient(() =>
      ctx.put(`/files/${otherProject}/${cachedSources.roles}/${path}`, { data: archive, headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/gzip' } }),
    );
    await expectStatus(put, [200, 201], `upload ${path}`);
    psql(`
INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size, media_type, version_id)
SELECT ${remote}, s.path, s.parent_path, 'file', s.blob_sha256, s.size, 'application/gzip', v.id
  FROM items s, package_versions v JOIN packages p ON p.id = v.package_id
 WHERE s.repo_id = ${source} AND s.path = ${lit(path)} AND s.trashed_at IS NULL
   AND p.repo_id = ${remote} AND p.name = ${lit(role.name)} AND v.version = ${lit(role.version)}
ON CONFLICT DO NOTHING;`);
  }
  psql(`${remoteCollectionRows(remote, collectionPath)}
INSERT INTO job (id, kind, queue, dedup_key, dedup_mode, target_kind, target_key)
SELECT gen_random_uuid(), 'ansible-reindex', 'index', 'index:' || ${remote}, 'coalesce', 'repository', ${remote}::text
ON CONFLICT DO NOTHING;`);
}
