import { FormatDescriptor } from '../../app/api/repositories-api';
import { FormatName } from '../../app/shared/per-format';

/**
 * A format as the Bastion's views read it: its key, the name a screen shows, the clients a version's commands name, whether it is the
 * system's alone, how a name holds a namespace, its documentation and the kinds of signature it knows. What a screen of a repository's
 * settings would read (presets, periods, the settings' schema) is left at a neutral value: no page of the Bastion shows it.
 */
type Entry = Pick<FormatDescriptor, 'displayName' | 'clients'> & Partial<Omit<FormatDescriptor, 'name'>>;

function format(f: Entry & Pick<FormatDescriptor, 'name'>): FormatDescriptor {
  return {
    classes: ['local', 'remote', 'virtual'],
    // The client addresses are the server's (R-ARCH-007): the set-up documents carry them, no page reads them from here.
    protocolBasePath: '',
    layout: f.name,
    upstreamPresets: [],
    defaultMetadataTtlSeconds: null,
    defaultNotFoundTtlSeconds: null,
    defaultMaxArtifactBytes: null,
    patternSubject: 'name',
    packageNames: true,
    sourceAccess: false,
    pathPatterns: true,
    priorityMembers: false,
    pinsAndClaims: false,
    checksumSidecars: false,
    vulnerabilityScanning: false,
    yanks: false,
    copies: false,
    renames: false,
    mirror: false,
    passThrough: false,
    settingsSchema: null,
    wiki: false,
    unlistable: false,
    systemOnly: false,
    namespaces: null,
    signatureKinds: [],
    signingKeys: null,
    indexState: false,
    upstreamSignatures: false,
    refusedKeys: [],
    refusedKeysReason: null,
    ...f,
  };
}

/**
 * The formats of the product as the main installation's `GET /api/v1/formats` names them (internal/formats/*, R-REPO-003), for the
 * Bastion's application, whose catalogue holds no format descriptor (Q-UI-1436): a page shows a format's name, never its key
 * (R-UI-006). A format the table does not know shows its key. The spec `bastion.spec.ts` holds the table to the fakes' catalogue,
 * which mirrors the server's. The names stay the server's here; the read (`BastionFormatCatalog`) gives `generic` and `clamav` the
 * UI's words, and a page names a client by `FORMAT_CLIENTS` (R-UI-272).
 */
const TABLE: Readonly<Record<FormatName, Entry>> = {
  npm: {
    displayName: 'npm',
    clients: [
      { id: 'npm', displayName: 'npm' },
      { id: 'pnpm', displayName: 'pnpm' },
      { id: 'yarn', displayName: 'Yarn Berry (2 and later)' },
      { id: 'yarn-classic', displayName: 'Yarn Classic (1.x)' },
    ],
    namespaces: { kind: 'scope', separator: '/', marker: '@', nested: false },
    vulnerabilityScanning: true,
    wiki: true,
    signatureKinds: [
      { name: 'registry signature', role: 'registry' },
      { name: 'provenance attestation', role: 'provenance' },
      { name: 'publish attestation', role: 'registry' },
    ],
  },
  nuget: {
    displayName: 'NuGet',
    clients: [
      { id: 'dotnet', displayName: '.NET CLI (dotnet)' },
      { id: 'nuget', displayName: 'nuget.exe' },
      { id: 'visual-studio', displayName: 'Visual Studio 2022' },
      // PowerShell and Chocolatey read the v2 feed, which a Bastion passes on as the client sent it (formats/nuget.md R-NUGET-048).
      { id: 'powershell', displayName: 'PowerShell (PSResourceGet)' },
      { id: 'chocolatey', displayName: 'Chocolatey CLI (choco)' },
    ],
    vulnerabilityScanning: true,
    wiki: true,
    signatureKinds: [
      { name: 'author signature', role: 'publisher' },
      { name: 'repository signature', role: 'registry' },
    ],
  },
  oci: {
    displayName: 'OCI (Docker)',
    clients: [
      { id: 'docker', displayName: 'Docker CLI (with Buildx)' },
      { id: 'podman', displayName: 'Podman' },
      { id: 'helm', displayName: 'Helm' },
    ],
    namespaces: { kind: 'path', separator: '/', marker: '', nested: true },
    vulnerabilityScanning: true,
    signatureKinds: [
      { name: 'Notation', role: 'publisher' },
      { name: 'Sigstore bundle', role: 'publisher' },
      { name: 'cosign signature', role: 'publisher' },
      { name: 'provenance attestation', role: 'provenance' },
      { name: 'attestation or SBOM', role: 'attestation' },
    ],
  },
  deb: {
    displayName: 'Debian (APT)',
    clients: [{ id: 'apt', displayName: 'APT (apt, apt-get)' }],
    vulnerabilityScanning: true,
    signatureKinds: [{ name: 'release signature', role: 'registry' }],
  },
  ansible: {
    displayName: 'Ansible Galaxy',
    clients: [{ id: 'ansible-galaxy', displayName: 'Ansible Galaxy (ansible-galaxy)' }],
    namespaces: { kind: 'namespace', separator: '.', marker: '', nested: false },
    wiki: true,
    signatureKinds: [
      { name: 'signing service signature', role: 'registry' },
      { name: 'uploaded signature', role: 'publisher' },
    ],
  },
  generic: {
    displayName: 'Generic',
    classes: ['local'],
    patternSubject: 'path',
    packageNames: false,
    clients: [
      { id: 'curl', displayName: 'curl' },
      { id: 'wget', displayName: 'wget' },
      { id: 'powershell', displayName: 'PowerShell (Invoke-WebRequest)' },
    ],
    signatureKinds: [{ name: 'signature file', role: 'publisher' }],
  },
  clamav: {
    displayName: 'ClamAV definitions',
    classes: ['local'],
    patternSubject: 'path',
    clients: [{ id: 'freshclam', displayName: 'freshclam' }],
    systemOnly: true,
  },
  terraform: {
    displayName: 'Terraform',
    classes: ['local'],
    clients: [
      { id: 'terraform', displayName: 'Terraform' },
      { id: 'tofu', displayName: 'OpenTofu' },
    ],
    namespaces: { kind: 'namespace', separator: '/', marker: '', nested: false },
  },
  huggingface: {
    displayName: 'Hugging Face',
    classes: ['remote'],
    clients: [
      { id: 'hf', displayName: 'hf and huggingface_hub' },
      { id: 'llama.cpp', displayName: 'llama.cpp' },
    ],
  },
  ollama: {
    displayName: 'Ollama',
    classes: ['local'],
    clients: [{ id: 'ollama', displayName: 'Ollama' }],
    namespaces: { kind: 'namespace', separator: '/', marker: '', nested: false },
  },
  pypi: {
    displayName: 'PyPI',
    classes: ['local'],
    clients: [],
  },
  helm: {
    displayName: 'Helm',
    classes: ['local'],
    clients: [],
  },
  go: {
    displayName: 'Go',
    classes: ['local'],
    clients: [],
  },
  maven: {
    displayName: 'Maven',
    classes: ['local'],
    clients: [],
  },
  apk: {
    displayName: 'Alpine (apk)',
    classes: ['local'],
    clients: [],
  },
  conda: {
    displayName: 'Conda',
    classes: ['local'],
    clients: [],
  },
  rpm: {
    displayName: 'RPM (YUM/DNF)',
    classes: ['local'],
    clients: [],
  },
  cargo: {
    displayName: 'Cargo',
    classes: ['local'],
    clients: [],
  },
  composer: {
    displayName: 'Composer',
    classes: ['local'],
    clients: [],
  },
  rubygems: {
    displayName: 'RubyGems',
    classes: ['local'],
    clients: [],
  },
};

export const BASTION_FORMATS: readonly FormatDescriptor[] = Object.entries(TABLE).map(([name, f]) => format({ name, ...f }));
